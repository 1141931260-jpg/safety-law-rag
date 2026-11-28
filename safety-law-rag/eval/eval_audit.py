#!/usr/bin/env python3
"""Offline SOP compliance audit benchmark script (Python 3 stdlib only).

Uploads seeded faulty SOP samples to /api/audit/jobs, consumes SSE stream until completion,
and compares results against sop_ground_truth.json to compute:
- Defect Recall (检出率)
- False Positive Rate (误报率)
- Quote Verification Pass Rate (引文代码校验通过率)
- Average Duration & Token Cost
"""

import argparse
import json
import pathlib
import sys
import time
import urllib.error
import urllib.request
import uuid


def upload_multipart(url: str, file_path: pathlib.Path, fields: dict, timeout: int = 120) -> dict:
    boundary = f"----EvalBoundary{uuid.uuid4().hex}"
    body = bytearray()

    for key, val in fields.items():
        body.extend(f"--{boundary}\r\n".encode("utf-8"))
        body.extend(f'Content-Disposition: form-data; name="{key}"\r\n\r\n{val}\r\n'.encode("utf-8"))

    body.extend(f"--{boundary}\r\n".encode("utf-8"))
    body.extend(
        f'Content-Disposition: form-data; name="file"; filename="{file_path.name}"\r\n'
        f"Content-Type: application/octet-stream\r\n\r\n".encode("utf-8")
    )
    body.extend(file_path.read_bytes())
    body.extend(f"\r\n--{boundary}--\r\n".encode("utf-8"))

    req = urllib.request.Request(
        url,
        data=bytes(body),
        headers={"Content-Type": f"multipart/form-data; boundary={boundary}"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def consume_sse_until_done(url: str, timeout: int = 300) -> None:
    req = urllib.request.Request(url, headers={"Accept": "text/event-stream"}, method="GET")
    with urllib.request.urlopen(req, timeout=timeout) as resp:
        event_name = ""
        for raw_line in resp:
            line = raw_line.decode("utf-8", errors="replace").strip()
            if line.startswith("event:"):
                event_name = line[len("event:") :].strip()
            elif line.startswith("data:"):
                if event_name in ("done", "app_error"):
                    break


def get_json(url: str, timeout: int = 60) -> dict:
    with urllib.request.urlopen(url, timeout=timeout) as resp:
        return json.loads(resp.read().decode("utf-8"))


def delete_url(url: str, timeout: int = 30) -> None:
    req = urllib.request.Request(url, method="DELETE")
    try:
        with urllib.request.urlopen(req, timeout=timeout):
            pass
    except urllib.error.URLError:
        pass


def render_markdown(base_url: str, sample_rows: list, agg: dict) -> str:
    lines = [
        "# SOP 合规自查引擎评测报告 (`eval_audit.py`)",
        "",
        f"- 评测目标：`{base_url}`",
        f"- 埋雷测试 SOP 样本数：{len(sample_rows)}",
        "",
        "## 总体指标",
        "",
        "| 指标 | 结果 |",
        "| :--- | :--- |",
        f"| 缺陷检出率 (Defect Recall) | **{agg['recall']:.1f}%** ({agg['tp']}/{agg['total_defects']}) |",
        f"| 误报率 (False Positive Rate) | **{agg['fpr']:.1f}%** ({agg['fp']}/{agg['total_clean']}) |",
        f"| SOP 引文代码核验通过率 | **{agg['quote_verified_rate']:.1f}%** ({agg['quote_verified']}/{agg['quote_checked']}) |",
        f"| 单份平均审核耗时 | **{agg['avg_duration_s']:.2f} s** |",
        f"| 单份平均 Token 消耗 (Prompt / Completion) | **{agg['avg_prompt_tokens']:.0f} / {agg['avg_completion_tokens']:.0f}** |",
        "",
        "## 分样本明细",
        "",
        "| 样本 | 缺陷检出 (TP/Total) | 误报 (FP/Clean) | 引文核验 | 耗时 (s) | Token (In/Out) |",
        "| :--- | :---: | :---: | :---: | :---: | :---: |",
    ]
    for r in sample_rows:
        lines.append(
            f"| {r['sample_id']} | {r['tp']}/{r['expected_defects']} ({r['recall']:.0f}%) "
            f"| {r['fp']}/{r['expected_clean']} ({r['fpr']:.0f}%) "
            f"| {r['quote_verified']}/{r['quote_checked']} | {r['duration_s']:.2f} "
            f"| {r['prompt_tokens']}/{r['completion_tokens']} |"
        )
    lines.append("")
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description="Evaluate safety-law-rag SOP audit engine")
    parser.add_argument("--base-url", default="http://127.0.0.1:8080", help="Backend base URL")
    parser.add_argument(
        "--dataset",
        default=str(pathlib.Path(__file__).parent / "datasets" / "sop_ground_truth.json"),
        help="Path to SOP ground truth JSON",
    )
    parser.add_argument(
        "--report",
        default=str(pathlib.Path(__file__).parent / "report_audit.md"),
        help="Markdown report output path",
    )
    parser.add_argument("--cleanup", action="store_true", help="Delete created audit jobs after evaluation")
    parser.add_argument("--dry-run", action="store_true", help="Validate SOP files & ground truth without calling API")
    args = parser.parse_args()

    dataset_path = pathlib.Path(args.dataset)
    samples = json.loads(dataset_path.read_text(encoding="utf-8"))
    print(f"Loaded {len(samples)} seeded SOP benchmark samples.")

    for sample in samples:
        sop_file = dataset_path.parent / sample["file"]
        if not sop_file.exists():
            print(f"Missing SOP file: {sop_file}", file=sys.stderr)
            return 1
        defects = set(sample["expected_defect_rules"])
        clean = set(sample["expected_compliant_rules"])
        if defects & clean:
            print(f"Overlap between defects and compliant rules in {sample['sample_id']}", file=sys.stderr)
            return 1
        print(f"  - {sample['sample_id']}: {sop_file.name} ({len(defects)} defects, {len(clean)} compliant)")

    if args.dry_run:
        print("Dry-run validation passed.")
        return 0

    base = args.base_url.rstrip("/")
    sample_rows = []
    tot_tp = tot_defects = tot_fp = tot_clean = 0
    tot_qv = tot_qc = 0
    tot_dur = 0.0
    tot_pt = tot_ct = 0

    for sample in samples:
        sop_file = dataset_path.parent / sample["file"]
        t0 = time.perf_counter()
        job = upload_multipart(
            f"{base}/api/audit/jobs",
            sop_file,
            {
                "standard_code": sample.get("standard_code", "GB 30871-2022"),
                "category": sample.get("category", "动火作业"),
            },
        )
        job_id = job["id"]
        consume_sse_until_done(f"{base}/api/audit/jobs/{job_id}/stream")
        detail = get_json(f"{base}/api/audit/jobs/{job_id}")
        wall_s = time.perf_counter() - t0

        job_info = detail["job"]
        findings = detail["findings"]
        by_rule = {f["rule_id"]: f for f in findings}

        exp_defects = sample["expected_defect_rules"]
        exp_clean = sample["expected_compliant_rules"]

        needs_review = sum(1 for f in findings if f.get("verdict") == "needs_review")
        if findings and needs_review == len(findings):
            sample_err = findings[0].get("gap_analysis", "all batches failed")
            print(f"[{sample['sample_id']}] ABORT: all {len(findings)} rules failed ({sample_err})", file=sys.stderr)
            if args.cleanup:
                delete_url(f"{base}/api/audit/jobs/{job_id}")
            return 2

        tp = sum(1 for r in exp_defects if by_rule.get(r, {}).get("verdict") in ("gap", "partial"))
        fp = sum(1 for r in exp_clean if by_rule.get(r, {}).get("verdict") in ("gap", "partial"))
        qv = sum(1 for f in findings if f.get("quote_status") == "verified")
        qc = sum(1 for f in findings if f.get("quote_status") in ("verified", "unverified"))

        duration_s = (job_info.get("duration_ms", 0) / 1000.0) or wall_s
        pt = int(job_info.get("prompt_tokens", 0))
        ct = int(job_info.get("completion_tokens", 0))

        tot_tp += tp
        tot_defects += len(exp_defects)
        tot_fp += fp
        tot_clean += len(exp_clean)
        tot_qv += qv
        tot_qc += qc
        tot_dur += duration_s
        tot_pt += pt
        tot_ct += ct

        row = {
            "sample_id": sample["sample_id"],
            "tp": tp,
            "expected_defects": len(exp_defects),
            "recall": (tp / len(exp_defects) * 100.0) if exp_defects else 0.0,
            "fp": fp,
            "expected_clean": len(exp_clean),
            "fpr": (fp / len(exp_clean) * 100.0) if exp_clean else 0.0,
            "quote_verified": qv,
            "quote_checked": qc,
            "duration_s": duration_s,
            "prompt_tokens": pt,
            "completion_tokens": ct,
        }
        sample_rows.append(row)
        print(
            f"[{sample['sample_id']}] Recall={row['recall']:.1f}% ({tp}/{len(exp_defects)}) "
            f"FPR={row['fpr']:.1f}% ({fp}/{len(exp_clean)}) Quotes={qv}/{qc} Time={duration_s:.2f}s"
        )

        if args.cleanup:
            delete_url(f"{base}/api/audit/jobs/{job_id}")

    n = max(1, len(sample_rows))
    agg = {
        "tp": tot_tp,
        "total_defects": tot_defects,
        "recall": (tot_tp / tot_defects * 100.0) if tot_defects else 0.0,
        "fp": tot_fp,
        "total_clean": tot_clean,
        "fpr": (tot_fp / tot_clean * 100.0) if tot_clean else 0.0,
        "quote_verified": tot_qv,
        "quote_checked": tot_qc,
        "quote_verified_rate": (tot_qv / tot_qc * 100.0) if tot_qc else 100.0,
        "avg_duration_s": tot_dur / n,
        "avg_prompt_tokens": tot_pt / n,
        "avg_completion_tokens": tot_ct / n,
    }

    md = render_markdown(args.base_url, sample_rows, agg)
    out_path = pathlib.Path(args.report)
    out_path.write_text(md, encoding="utf-8")
    print(f"\nReport written to {out_path}")
    print(f"Defect Recall={agg['recall']:.1f}% | FPR={agg['fpr']:.1f}% | Avg Time={agg['avg_duration_s']:.2f}s")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
