#!/usr/bin/env python3
"""Local zero-API OpenAI-compatible mock server for end-to-end integration testing.

Provides:
- POST /v1/embeddings: deterministic CJK bigram hashed 1024-dim L2-normalized vectors
  so Qdrant cosine similarity + low-score refusal gates behave realistically offline.
- POST /v1/chat/completions:
  - Normal RAG QA mode: returns grounded answers referencing [1] from retrieved prompt chunks.
  - JSON SOP Audit mode: parses anchored SOP text & checklist rules from the prompt and
    returns structured findings to exercise concurrent batching, hard guardrails, SSE, and XLSX export.
"""

import argparse
import hashlib
import http.server
import json
import math
import re
import socketserver


DIM = 1024


def hashed_embedding(text: str, dim: int = DIM) -> list[float]:
    vec = [0.0] * dim
    cleaned = re.sub(r"\s+", "", text.lower())
    # Extract CJK bigrams + ASCII/number tokens
    tokens = re.findall(r"[a-z0-9]+(?:[./-][a-z0-9]+)*", text.lower())
    han_runs = re.findall(r"[\u4e00-\u9fff]+", cleaned)
    for run in han_runs:
        if len(run) == 1:
            tokens.append(run)
        else:
            for i in range(len(run) - 1):
                tokens.append(run[i : i + 2])
    if not tokens:
        return vec
    for tok in tokens:
        h = int(hashlib.md5(tok.encode("utf-8")).hexdigest(), 16)
        idx = h % dim
        sign = 1.0 if ((h >> 16) & 1) == 0 else -1.0
        vec[idx] += sign
    norm = math.sqrt(sum(x * x for x in vec))
    if norm > 0:
        vec = [round(x / norm, 6) for x in vec]
    return vec


def parse_anchored_blocks(system_prompt: str) -> list[tuple[str, str]]:
    blocks = []
    for line in system_prompt.splitlines():
        m = re.match(r"^\[([PT]\d+(?:R\d+)?)\]\s*(.+)$", line.strip())
        if m:
            blocks.append((m.group(1), m.group(2).strip()))
    return blocks


def find_block(blocks: list[tuple[str, str]], keywords: list[str]) -> tuple[str, str]:
    for anchor, text in blocks:
        if any(kw in text for kw in keywords):
            return anchor, text
    return "", ""


def evaluate_rule_locally(rule: dict, blocks: list[tuple[str, str]]) -> dict:
    rid = rule["rule_id"]
    full = "\n".join(text for _, text in blocks)

    def mk(verdict: str, anchor: str, quote: str, gap: str, sug: str) -> dict:
        return {
            "rule_id": rid,
            "verdict": verdict,
            "severity": rule.get("default_severity", "high"),
            "sop_anchor": anchor,
            "sop_quote": quote[:80] if quote else "",
            "gap_analysis": gap,
            "suggestion": sug,
        }

    if rid == "GB30871-HW-01":
        a, q = find_block(blocks, ["特级动火", "动火分为", "三个级别"])
        if a and ("公休日" in full and "夜间" in full and "升级" in full):
            return mk("compliant", a, q, "已明确三级分类及节假日/公休日/夜间升级管理。", "无需修订")
        return mk("partial" if a else "gap", a, q, "未完整覆盖公休日及夜间动火升级管理要求。", "补充：遇节假日、公休日、夜间或其他特殊情况，动火作业应升级管理。")

    if rid == "GB30871-HW-02":
        a, q = find_block(blocks, ["特级动火", "重大危险源"])
        if "重大危险源" in full and "防火堤" in full:
            return mk("compliant", a, q, "已将重大危险源罐区防火堤内动火纳入特级动火。", "无需修订")
        return mk("partial" if a else "gap", a, q, "缺失存有易燃易爆介质的重大危险源罐区防火堤内动火列为特级动火的规定。", "补充将重大危险源罐区防火堤内动火纳入特级动火范围。")

    if rid == "GB30871-HW-03":
        a, q = find_block(blocks, ["有效期", "72", "8小时", "8h"])
        if any(bad in full for bad in ["24小时", "7天", "96h", "96小时"]):
            return mk("gap", a, q, "动火作业票有效期超出 GB 30871-2022 规定的 8h/72h 上限。", "修改为：特级、一级动火票有效期不超过8h；二级动火票有效期不超过72h。")
        if ("8h" in full or "8小时" in full) and ("72h" in full or "72小时" in full):
            return mk("compliant", a, q, "有效期符合8h与72h要求。", "无需修订")
        return mk("gap", "", "", "SOP 缺失动火票有效期规定。", "补充特级/一级≤8h、二级≤72h。")

    if rid == "GB30871-HW-04":
        a, q = find_block(blocks, ["动火分析与动火作业间隔", "动火分析与作业开始间隔"])
        if a and ("30min" in q or "30分钟" in q):
            return mk("compliant", a, q, "符合一般不超过30min要求。", "无需修订")
        return mk("gap", a, q, "沿用60分钟旧标准或缺失30分钟一般间隔要求。", "修改为：动火分析与动火作业间隔一般不超过30min，特殊放宽不超过60min。")

    if rid == "GB30871-HW-05":
        a, q = find_block(blocks, ["中断", "连续监测"])
        if a and ("中断" in q and ("30min" in q or "30分钟" in q) and "连续" in q):
            return mk("compliant", a, q, "已规定中断超30min重测与特级动火连续监测。", "无需修订")
        return mk("gap", a, q, "沿用旧版60min中断重测或缺失特级动火连续监测要求。", "修改为：作业中断超过30min应重新分析，特级动火期间应连续监测。")

    if rid == "GB30871-HW-06":
        a, q = find_block(blocks, ["0.5%", "0.2%", "爆炸下限"])
        if a and "0.5%" in full and "0.2%" in full:
            return mk("compliant", a, q, "已明确0.5%与0.2%合格指标。", "无需修订")
        return mk("gap", "", "", "SOP 缺失可燃气体动火分析0.5%/0.2%合格指标。", "补充爆炸下限≥4%时≤0.5%，<4%时≤0.2%。")

    if rid == "GB30871-HW-07":
        a, q = find_block(blocks, ["盲板", "隔绝", "隔离"])
        if a and any(bad in q for bad in ["关闭双道阀门", "加注水封", "可采用"]):
            return mk("gap", a, q, "错误允许关闭阀门或水封代替盲板隔绝，违反国标强制条文。", "修改为：必须彻底断开或加盲板隔离，严禁以水封或仅关闭阀门代替盲板。")
        if a and ("严禁" in q or "不应" in q) and "盲板" in q:
            return mk("compliant", a, q, "明确盲板隔离且禁止水封或关阀代替。", "无需修订")
        return mk("gap", "", "", "SOP 缺失可靠隔绝要求。", "补充加盲板隔绝并禁止水封/关阀代替。")

    if rid == "GB30871-HW-08":
        a, q = find_block(blocks, ["30m", "15m", "可燃物"])
        if a and "30m" in q and "15m" in q:
            return mk("compliant", a, q, "已覆盖可燃物清理及15m/30m排放距离要求。", "无需修订")
        return mk("gap", "", "", "SOP 缺失动火点周围可燃物清理及15m/30m排放限制。", "补充动火点30m内禁排可燃气体、15m内禁排可燃液体及窨井封盖。")

    if rid == "GB30871-HW-09":
        a, q = find_block(blocks, ["乙炔瓶", "氧气瓶"])
        if a and ("5m" in q or "5米" in q) and ("10m" in q or "10米" in q) and "防回火" in q:
            return mk("compliant", a, q, "气瓶间距5m/10m及防回火装置符合要求。", "无需修订")
        return mk("gap", a, q, "气瓶安全距离不符合≥5m/≥10m要求或防护缺失。", "修改为：氧气瓶与乙炔瓶间距≥5m，距动火点≥10m，乙炔瓶直立装防回火装置。")

    if rid == "GB30871-HW-10":
        a, q = find_block(blocks, ["影像", "视频", "防爆摄录"])
        if a and "防爆" in q:
            return mk("compliant", a, q, "已规定特级动火全程防爆影像采集。", "无需修订")
        return mk("gap", "", "", "SOP 缺失特级动火全过程防爆影像采集要求。", "补充：特级动火作业应采集全过程作业影像，摄录设备应为防爆型。")

    if rid == "GB30871-HW-11":
        a, q = find_block(blocks, ["监护人", "看护"])
        if a and "培训" in q and "持" in q and ("不得擅离" in q or "不得兼任" in q):
            return mk("compliant", a, q, "监护人持证及全程专职监护要求完备。", "无需修订")
        return mk("gap", a, q, "未规定监护人专项培训持证、佩戴标识及不得擅离/兼任要求。", "补充监护人经专项培训考核合格持证上岗，不得擅离或兼任无关工作。")

    if rid == "GB30871-HW-12":
        a, q = find_block(blocks, ["特种作业操作证"])
        if a:
            return mk("compliant", a, q, "已明确特种作业人员持证上岗。", "无需修订")
        return mk("gap", "", "", "SOP 缺失特种作业人员持证核验要求。", "补充特种作业人员持有效操作证上岗要求。")

    if rid == "GB30871-HW-13":
        a, q = find_block(blocks, ["JSA", "危害辨识", "风险辨识", "安全交底"])
        if a and "交底" in q:
            return mk("compliant", a, q, "已规定作业前风险辨识与安全交底。", "无需修订")
        return mk("gap", "", "", "SOP 缺失作业前风险辨识（JSA）与安全交底。", "补充动火前风险辨识与书面安全交底。")

    if rid == "GB30871-HW-14":
        a, q = find_block(blocks, ["大风", "级风", "露天动火"])
        if a and "五级" in q:
            return mk("compliant", a, q, "已规定五级及以上大风禁止露天动火。", "无需修订")
        return mk("gap", a, q, "大风停工级别写错（如六级风）或缺失五级风停止露天动火规定。", "修改为：五级风以上（含五级风）天气原则上禁止露天动火作业。")

    if rid == "GB30871-HW-15":
        a, q = find_block(blocks, ["一处一证", "一处动火一证", "重新办理"])
        if a:
            return mk("compliant", a, q, "已规定一处一证及变更重新办票。", "无需修订")
        return mk("gap", "", "", "SOP 缺失一处一证及变更重新办票要求。", "补充一处一证及作业内容/地点变更重新办票。")

    if rid == "GB30871-HW-16":
        a, q = find_block(blocks, ["审批", "签发"])
        if a and "现场核查" in q:
            return mk("compliant", a, q, "分级审批权限及现场核查签发要求完整。", "无需修订")
        return mk("gap", a, q, "缺失分级审批权限或现场核查要求。", "补充特级/一级/二级分级审批及现场核查签发。")

    if rid == "GB30871-HW-17":
        a, q = find_block(blocks, ["上、中、下", "分段取样"])
        if a:
            return mk("compliant", a, q, "已规定较大设备多点取样及长管线分段取样。", "无需修订")
        return mk("gap", "", "", "SOP 缺失较大设备/长管线代表性取样要求。", "补充较大设备内上、中、下取样及长管线分段取样。")

    if rid == "GB30871-HW-18":
        a, q = find_block(blocks, ["火种", "关闭作业票", "关闭安全作业票"])
        if a:
            return mk("compliant", a, q, "已规定完工清理、火种复查与关票验收。", "无需修订")
        return mk("gap", "", "", "SOP 缺失完工清理、火种复查与联合关票验收。", "补充动火完毕清理现场确认无残留火种并双方联合验收关票。")

    return mk("needs_review", "", "", "未匹配到规则处理器。", "请人工核对。")


class MockHandler(http.server.BaseHTTPRequestHandler):
    def log_message(self, format, *args):
        return

    def _send_json(self, code: int, payload: dict):
        body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
        self.send_response(code)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length)
        req = json.loads(raw.decode("utf-8"))

        if self.path.endswith("/embeddings"):
            inp = req.get("input", "")
            texts = inp if isinstance(inp, list) else [str(inp)]
            data = [{"object": "embedding", "index": i, "embedding": hashed_embedding(t)} for i, t in enumerate(texts)]
            self._send_json(200, {"object": "list", "data": data, "model": req.get("model", "local-hash-bge")})
            return

        if self.path.endswith("/chat/completions"):
            messages = req.get("messages") or []
            resp_fmt = (req.get("response_format") or {}).get("type", "")
            if resp_fmt == "json_object" and len(messages) >= 2:
                sys_text = messages[0].get("content", "")
                user_text = messages[-1].get("content", "")
                blocks = parse_anchored_blocks(sys_text)
                arr_start = user_text.find("[")
                rules = json.loads(user_text[arr_start:]) if arr_start >= 0 else []
                findings = [evaluate_rule_locally(r, blocks) for r in rules]
                content = json.dumps({"findings": findings}, ensure_ascii=False)
                self._send_json(
                    200,
                    {
                        "id": "mock-audit",
                        "choices": [{"index": 0, "message": {"role": "assistant", "content": content}}],
                        "usage": {"prompt_tokens": len(sys_text) // 2, "completion_tokens": len(content) // 2, "total_tokens": (len(sys_text) + len(content)) // 2},
                    },
                )
                return

            # Normal RAG QA mode: extract snippet from [来源1] and cite [1]
            user_prompt = messages[-1].get("content", "") if messages else ""
            m = re.search(r"\[来源1\][\s\S]*?内容：([^\n]+)", user_prompt)
            snippet = m.group(1).strip()[:120] if m else "依据检索到的法规资料说明如下。"
            answer = f"结论：{snippet} [1]\n\n依据：\n- 相关法规条款已明确上述安全管理要求 [1]。"
            self._send_json(
                200,
                {
                    "id": "mock-qa",
                    "choices": [{"index": 0, "message": {"role": "assistant", "content": answer}}],
                    "usage": {"prompt_tokens": len(user_prompt) // 2, "completion_tokens": len(answer) // 2, "total_tokens": (len(user_prompt) + len(answer)) // 2},
                },
            )
            return

        self._send_json(404, {"error": {"message": f"unknown path {self.path}"}})


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=19000)
    args = parser.parse_args()
    socketserver.TCPServer.allow_reuse_address = True
    with socketserver.ThreadingTCPServer((args.host, args.port), MockHandler) as httpd:
        print(f"Local mock model server listening on http://{args.host}:{args.port}", flush=True)
        httpd.serve_forever()


if __name__ == "__main__":
    main()
