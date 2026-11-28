# 离线自动化评测脚手架 (`eval/`)

仅使用 Python 3 标准库（零第三方依赖，不参与桌面端打包），用于量化验证 V2 双引擎的**检索召回率、越界拒答准确率、SOP 缺陷检出率、误报率、引文核验通过率与 Token/耗时成本**。

## 强烈建议：在独立隔离实例上跑评测（避免污染正式库）

```powershell
# 在 backend/ 目录启动一个独立端口和独立数据库/Qdrant集合的评测实例
$env:APP_PORT="18088"
$env:APP_HOST="127.0.0.1"
$env:SQLITE_PATH="./eval_tmp/eval.db"
$env:UPLOAD_DIR="./eval_tmp/uploads"
$env:QDRANT_COLLECTION="safety_law_eval"
go run ./cmd/server
```

## 运行命令

```powershell
# 1. 校验数据集格式（无需启动后端）
python eval/eval_rag.py --dry-run
python eval/eval_audit.py --dry-run

# 2. 运行 25 题 EHS 法规问答评测（含 5 道越界拒答陷阱题）
python eval/eval_rag.py --base-url http://127.0.0.1:18088

# 3. 运行 3 份埋雷 SOP 体检评测（自动输出 Markdown 报告，--cleanup 可在结束后清理评测任务）
python eval/eval_audit.py --base-url http://127.0.0.1:18088 --cleanup
```

## 埋雷测试 SOP 样本说明

位于 `eval/datasets/sop_samples/`，也可以直接在前端 **SOP 合规体检** 页面上传体验：
- `sop_01_legacy_2014_traps.md`：旧版 2014 陷阱样本（8 处过时数值/缺失，如 60min 间隔、水封/双阀代盲板、一级票 24h 等）
- `sop_02_minimal_missing.md`：简陋缺失样本（6 处关键条款完全缺失）
- `sop_03_high_compliance.md`：高合规对照组（仅埋 2 处细微偏差，用于精准衡量误报率）
