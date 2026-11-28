#!/usr/bin/env python3
"""Offline RAG benchmark script for safety-law-rag (Python 3 stdlib only).

Measures:
- Top-5 Clause / Keyword Recall on answerable EHS questions
- Out-of-domain Refusal Accuracy on unanswerable trap questions
- Post-hoc Citation Verification Pass Rate
- Average Latency (ms)
"""

import argparse
import json
import pathlib
import sys
import time
import urllib.error
import urllib.request


def post_json(url: str, payload: dict, timeout: int = 120) -> dict:
    data = json.dumps(payload).encode("utf-8")
    req = urllib.request.Request(
        url,
        data=data,
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def check_recall(item: dict, citations: list) -> bool:
    corpus = "\n".join(
        " ".join(
            [
                str(c.get("title", "")),
                str(c.get("doc_code", "")),
                str(c.get("clause_id", "")),
                str(c.get("breadcrumb", "")),
                str(c.get("content", "")),
                str(c.get("content_preview", "")),
            ]
        )
        for c in citations
    )
    clauses = item.get("expected_clauses") or []
    keywords = item.get("expected_keywords") or []

    clause_hit = any(cl in corpus for cl in clauses) if clauses else False
    kw_hit = all(kw in corpus for kw in keywords) if keywords else False
    return clause_hit or kw_hit


def render_markdown(summary: dict, rows: list) -> str:
    lines = [
        "# EHS 法规溯源问答评测报告 (`eval_rag.py`)",
        "",
        f"- 评测目标：`{summary['base_url']}`",
        f"- 样本总数：{summary['total']}（库内问答 {summary['answerable_total']} 题 + 越界陷阱 {summary['trap_total']} 题）",
        "",
        "## 核心指标汇总",
        "",
        "| 指标 | 结果 |",
        "| :--- | :--- |",
        f"| Top-5 条款/要点召回率 (Recall@5) | **{summary['recall_at_5']:.1f}%** ({summary['recall_hits']}/{summary['answerable_total']}) |",
        f"| 越界拒答准确率 (Refusal Accuracy) | **{summary['refusal_accuracy']:.1f}%** ({summary['refusal_hits']}/{summary['trap_total']}) |",
        f"| 误拒答率 (False Refusal Rate) | **{summary['false_refusal_rate']:.1f}%** ({summary['false_refusals']}/{summary['answerable_total']}) |",
        f"| 引文后置校验通过率 | **{summary['verification_rate']:.1f}%** ({summary['verified_hits']}/{summary['non_refused_answerable']}) |",
        f"| 平均响应耗时 | **{summary['avg_latency_ms']:.0f} ms** |",
        "",
        "## 逐题明细",
        "",
        "| ID | 类别 | 预期拒答 | 实际拒答 | Top-5 召回 | 引文校验 | 耗时 (ms) |",
        "| :--- | :--- | :---: | :---: | :---: | :---: | :---: |",
    ]
    for r in rows:
        lines.append(
            f"| {r['id']} | {r['category']} | {'是' if r['should_refuse'] else '否'} "
            f"| {'是' if r['rejected'] else '否'} | {r['recall_label']} | {r['verified_label']} | {r['latency_ms']:.0f} |"
        )
    lines.append("")
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description="Evaluate safety-law-rag QA pipeline")
    parser.add_argument("--base-url", default="http://127.0.0.1:8080", help="Backend base URL")
    parser.add_argument(
        "--dataset",
        default=str(pathlib.Path(__file__).parent / "datasets" / "rag_qa_25.json"),
        help="Path to QA benchmark JSON",
    )
    parser.add_argument(
        "--report",
        default=str(pathlib.Path(__file__).parent / "report_rag.md"),
        help="Markdown report output path",
    )
    parser.add_argument("--dry-run", action="store_true", help="Validate dataset without calling API")
    args = parser.parse_args()

    dataset = json.loads(pathlib.Path(args.dataset).read_text(encoding="utf-8"))
    answerable = [x for x in dataset if not x.get("should_refuse")]
    traps = [x for x in dataset if x.get("should_refuse")]
    print(f"Loaded {len(dataset)} QA items ({len(answerable)} answerable, {len(traps)} refusal traps).")

    if args.dry_run:
        for item in dataset:
            assert item.get("id") and item.get("question"), f"Invalid item: {item}"
        print("Dry-run validation passed.")
        return 0

    endpoint = args.base_url.rstrip("/") + "/api/chat"
    rows = []
    recall_hits = 0
    refusal_hits = 0
    false_refusals = 0
    verified_hits = 0
    non_refused_answerable = 0
    latencies = []

    for item in dataset:
        t0 = time.perf_counter()
        try:
            resp = post_json(endpoint, {"question": item["question"]})
        except urllib.error.URLError as exc:
            print(f"[{item['id']}] API request failed: {exc}", file=sys.stderr)
            return 1
        latency_ms = (time.perf_counter() - t0) * 1000.0
        latencies.append(latency_ms)

        analysis = resp.get("analysis") or {}
        verification = resp.get("verification") or {}
        citations = resp.get("citations") or []
        rejected = bool(analysis.get("rejected"))
        should_refuse = bool(item.get("should_refuse"))

        if should_refuse:
            if rejected or "未找到明确依据" in str(resp.get("answer", "")):
                refusal_hits += 1
            recall_label = "-"
            verified_label = "拒答" if rejected else "未拦截"
        else:
            recalled = check_recall(item, citations)
            if recalled:
                recall_hits += 1
            if rejected:
                false_refusals += 1
                verified_label = "误拒答"
            else:
                non_refused_answerable += 1
                if verification.get("verified"):
                    verified_hits += 1
                    verified_label = "✓"
                else:
                    verified_label = "⚠"
            recall_label = "✓" if recalled else "✗"

        rows.append(
            {
                "id": item["id"],
                "category": item.get("category", ""),
                "should_refuse": should_refuse,
                "rejected": rejected,
                "recall_label": recall_label,
                "verified_label": verified_label,
                "latency_ms": latency_ms,
            }
        )
        print(f"[{item['id']}] rejected={rejected} recall={recall_label} verified={verified_label} ({latency_ms:.0f}ms)")

    summary = {
        "base_url": args.base_url,
        "total": len(dataset),
        "answerable_total": len(answerable),
        "trap_total": len(traps),
        "recall_hits": recall_hits,
        "recall_at_5": (recall_hits / len(answerable) * 100.0) if answerable else 0.0,
        "refusal_hits": refusal_hits,
        "refusal_accuracy": (refusal_hits / len(traps) * 100.0) if traps else 0.0,
        "false_refusals": false_refusals,
        "false_refusal_rate": (false_refusals / len(answerable) * 100.0) if answerable else 0.0,
        "verified_hits": verified_hits,
        "non_refused_answerable": non_refused_answerable,
        "verification_rate": (verified_hits / non_refused_answerable * 100.0) if non_refused_answerable else 0.0,
        "avg_latency_ms": (sum(latencies) / len(latencies)) if latencies else 0.0,
    }

    md = render_markdown(summary, rows)
    out_path = pathlib.Path(args.report)
    out_path.write_text(md, encoding="utf-8")
    print(f"\nReport written to {out_path}")
    print(f"Recall@5={summary['recall_at_5']:.1f}% | RefusalAcc={summary['refusal_accuracy']:.1f}% | Verified={summary['verification_rate']:.1f}%")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
