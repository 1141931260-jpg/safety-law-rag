# EHS 合规智审 (`safety-law-rag` V2)

本地/私有化 **EHS 法规溯源问答 + SOP 合规差距自查** 双引擎系统，支持 Web 与 Windows 桌面端（内置 Qdrant、零 Docker、零 Python 运行时依赖）。

## 核心能力

### 1. 法规溯源问答（生产级防幻觉 RAG）
- **法规元数据与效力管理**：支持上传 `txt / md / pdf` 与手动录入，自动抽取标准号（如 `GB 30871-2022`）与施行日期，支持在线切换 `现行有效 / 已废止 / 尚未施行`，常规问答自动屏蔽已废止法规（历史对比查询自动放开）。
- **层级切块与纯净原文**：按法律体（`第X章 / 节 / 条`）与国标体（`5 / 5.1 / 5.1.5`）层级切分，独立存储结构化面包屑路径，保持原始条款文本纯净不破坏前端高亮。
- **三路混合检索 + 可选 Rerank**：精确条款匹配 + 纯 Go 中文二元 BM25 + Qdrant 向量召回 → RRF 融合 → 可选 `/v1/rerank` 重排（未配置时优雅降级）。
- **低分拒答与引文后置核验**：多维分数低于阈值时直接拦截不调用大模型；生成后自动校验 `[N]` 编号越界与回答中出现的条款号是否真实存在于召回原文，未通过项高亮标出 `unverified`。
- **原子重索引**：先全量 Embedding 与 Qdrant Upsert，再事务切换 SQLite chunks 并清理旧点，中途失败不丢索引。

### 2. SOP 合规体检（左右分屏复核台）
- **纯 Go 锚点解析**：上传 `.docx / .pdf / .md / .txt`，逐段及逐表格行提取为 `[P0001]` / `[T01R01]` 锚点（`.docx` 自动跳过 Word 修订删除 `<w:del>`）。
- **内置国标核查清单**：首版内置 **GB 30871-2022 动火作业 18 条核心刚性规则**（含旧版 2014 典型陷阱检测，如 30min vs 60min、严禁水封/关阀代盲板、特级防爆影像采集等）。
- **并发批处理 + 两道代码级硬校验**：
  - 后台独立并发核查（单批故障隔离标 `needs_review`），SSE 实时推送进度与结果，支持切页/刷新重连；
  - **硬校验 1（零假法条）**：国标标准号、条款号与权威原文全部按 `rule_id` 从本地库强制回填；
  - **硬校验 2（防篡改引文）**：代码校验模型摘录的 `sop_quote` 是否真实位于目标 `[Pxxxx]` 段落，不通过自动标 `unverified`。
- **复核闭环与报告导出**：点击右侧问题卡片自动平滑滚动并高亮左侧 SOP 原文；支持 `采纳修订 / 标记误报` 人工复核持久化，以及一键导出防公式注入的《合规差距自查报告.xlsx》。

### 3. 离线自动化评测 (`eval/`)
- 内置 25 题 EHS 问答集（含 5 道越界拒答陷阱题）与 3 份埋雷动火作业 SOP 样本，纯 Python 标准库运行 `eval/eval_rag.py` 与 `eval/eval_audit.py` 自动生成 Markdown 评测报告。

## 技术栈

- **后端**：Go 1.26、Fiber v2、SQLite (`modernc.org/sqlite`, WAL + 版本化迁移)、Qdrant REST、OpenAI-compatible Chat/Embedding/Rerank、SSE、`excelize/v2`
- **前端**：React 19、TypeScript、Vite 6、Tailwind CSS v4
- **桌面端**：Electron 35 + electron-builder（内置 `qdrant.exe` + 单二进制 `backend.exe`，运行数据隔离在 `userData` 目录）

## 本地开发启动

### 1. 启动 Qdrant
```bash
cd safety-law-rag
docker compose up -d
```

### 2. 配置后端环境变量
```powershell
cd safety-law-rag\backend
copy ..\.env.example .env
```
按需填写 `LLM_*`、`EMBEDDING_*` 以及可选的 `RERANK_*`（兼容硅基流动 / Jina / 百炼 `/v1/rerank`）。

### 3. 启动后端与前端
```powershell
# 后端（默认 :8080）
cd safety-law-rag\backend
go run ./cmd/server

# 前端（默认 :5173）
cd safety-law-rag\frontend
npm install
npm run dev
```

## 主要 API

- **知识库**：`POST /api/documents/upload`、`POST /api/documents/manual`、`GET /api/documents`、`GET /api/documents/:id`、`PUT /api/documents/:id/content`、`PUT /api/documents/:id/metadata`、`DELETE /api/documents/:id`
- **法规问答**：`POST /api/chat`、`GET /api/chat/stream`、`GET /api/conversations`、`GET /api/conversations/:id`、`DELETE /api/conversations/:id`
- **SOP 合规体检**：`GET /api/audit/checklists`、`POST /api/audit/jobs`、`GET /api/audit/jobs`、`GET /api/audit/jobs/:id`、`GET /api/audit/jobs/:id/stream`、`PATCH /api/audit/findings/:id/review`、`GET /api/audit/jobs/:id/export`
