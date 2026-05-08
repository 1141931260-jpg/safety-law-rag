# safety-law-rag

安全法律法规本地/私有化 RAG 系统。支持上传 `txt/md` 法规文件，后端解析、切块、生成向量并写入 Qdrant；前端提供流式法规问答、引用来源、知识库管理和历史对话。

<img width="2535" height="1243" alt="image" src="https://github.com/user-attachments/assets/ca5ebc51-46cb-4d63-b731-1977968bfa46" />

<img width="2511" height="1255" alt="image" src="https://github.com/user-attachments/assets/fefc46b4-0209-42c4-b6d2-bccfcbe766b4" />

<img width="2516" height="1242" alt="image" src="https://github.com/user-attachments/assets/b16e03e6-f2e2-4b37-be2a-00f5bd65b45c" />



## 模型说明

- 对话模型基于 DeepSeek v4。
- 向量模型使用 OpenAI-compatible Embedding 接口，可在 `backend/.env` 中配置。

## 技术栈

- 后端：Go、Fiber v2、SQLite、Qdrant REST、OpenAI-compatible Chat/Embedding、SSE
- 前端：React、TypeScript、Vite、Tailwind CSS v4、`@tailwindcss/vite`
- 部署：Docker Compose 启动 Qdrant

## 目录结构

```text
safety-law-rag/
  README.md
  docker-compose.yml
  image/
    app-chat.png
  backend/
  frontend/
```

## 本地启动

### 1. 启动 Qdrant

```bash
docker compose up -d
```

### 2. 配置后端环境变量

```bash
cd backend
copy ..\.env.example .env
```

按需填写 `.env` 中的 LLM 和 Embedding 配置。

### 3. 启动后端

```bash
cd backend
go mod tidy
go run ./cmd/server
```

默认监听 `http://localhost:8080`。

### 4. 启动前端

```bash
cd frontend
npm install
npm run dev
```

默认访问 `http://localhost:5173`。

## API 简要说明

- `GET /api/health`：健康检查
- `POST /api/documents/upload`：上传 `txt/md` 文件
- `GET /api/documents`：文档列表
- `POST /api/documents/:id/ingest`：解析、切块、向量化并入库
- `POST /api/chat`：非流式问答
- `GET /api/chat/stream`：SSE 流式问答
- `GET /api/conversations`：历史对话列表
- `GET /api/conversations/:id`：历史对话详情

## 功能

- 上传并索引 `txt/md` 法规文件
- 本地 SQLite 保存文档、切片、消息和历史对话
- Qdrant 向量检索法规片段
- 基于 DeepSeek v4 的流式法规问答
- 右侧引用来源展示，可折叠/展开
- 历史对话列表，支持点击恢复对话
- 主题化知识库与历史列表滚动条

## 常见问题

### Qdrant 连接失败

确认已执行：

```bash
docker compose up -d
```

并检查 `.env`：

```env
QDRANT_URL=http://localhost:6333
```

### Embedding 或 LLM 未配置

请填写：

```env
LLM_BASE_URL=
LLM_API_KEY=
LLM_MODEL=
EMBEDDING_BASE_URL=
EMBEDDING_API_KEY=
EMBEDDING_MODEL=
```

### PDF 能否上传

当前版本仅支持 `txt/md`，PDF 会返回：

```text
PDF parsing is not implemented yet
```

## 后续 TODO

- PDF 解析
- 文档删除与重新索引
- 更细粒度引用定位
- 更完善的错误提示
