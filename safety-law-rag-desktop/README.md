# safety-law-rag 桌面版（EHS 合规智审）

独立 Electron 桌面壳工程，自动打包 React 前端、`backend.exe` 和 Windows 原生 `qdrant.exe`，**无需安装 Docker 或 Python**，双击即用。

## 开发与打包

```powershell
cd safety-law-rag-desktop
npm install

# 构建 release 并启动桌面端预览
npm run start:release

# 打包 Windows 免安装目录 (dist-win/win-unpacked/safety-law-rag.exe)
npm run dist
```

## 运行与数据隔离说明

- **内置服务与本地绑定**：启动时自动在 `127.0.0.1` 上分配空闲端口拉起内置 `qdrant.exe` 与 `backend.exe`（并启用单实例锁，避免端口冲突）。
- **用户数据目录隔离**：所有可变运行数据（`data/app.db`、`data/qdrant`、`storage/uploads`、`logs` 与 `.env` 模型配置）均保存在系统 `userData/runtime/` 目录，升级覆盖安装包不会清空用户数据。
- **发行包默认不带开发密钥/测试数据**：`build-release.ps1` 默认仅复制 `.env.example` 模板而不复制开发机 `.env` 或本地库（如需显式打包演示数据，可运行 `scripts/build-release.ps1 -IncludeDevData`）。
