const { app, BrowserWindow, dialog, Menu } = require('electron');
const { spawn } = require('child_process');
const fs = require('fs');
const http = require('http');
const net = require('net');
const path = require('path');
const { pathToFileURL } = require('url');

const BACKEND_HOST = '127.0.0.1';
const DEFAULT_BACKEND_PORT = 18080;
const DEFAULT_QDRANT_HTTP_PORT = 16333;
const DEFAULT_QDRANT_GRPC_PORT = 16334;

let backendProcess = null;
let qdrantProcess = null;
let staticServer = null;
let mainWindow = null;
let backendPort = DEFAULT_BACKEND_PORT;
let qdrantHttpPort = DEFAULT_QDRANT_HTTP_PORT;
let qdrantGrpcPort = DEFAULT_QDRANT_GRPC_PORT;
let ownsQdrant = false;

function getReleaseRoot() {
  if (app.isPackaged) {
    return path.join(process.resourcesPath, 'release');
  }
  return path.join(__dirname, 'release');
}

// Keep all mutable runtime state (SQLite, Qdrant data, uploads, logs, user .env)
// inside Electron's userData directory so app upgrades never wipe user data
// and read-only install directories (e.g. Program Files) work safely.
function getRuntimeRoot() {
  return path.join(app.getPath('userData'), 'runtime');
}

function ensureRuntimeLayout(releaseRoot, runtimeRoot) {
  const dirs = [
    runtimeRoot,
    path.join(runtimeRoot, 'data'),
    path.join(runtimeRoot, 'data', 'qdrant'),
    path.join(runtimeRoot, 'storage', 'uploads'),
    path.join(runtimeRoot, 'logs'),
  ];
  for (const dir of dirs) {
    fs.mkdirSync(dir, { recursive: true });
  }

  const userEnvPath = path.join(runtimeRoot, '.env');
  if (!fs.existsSync(userEnvPath)) {
    const devEnv = path.join(releaseRoot, '.env');
    const exampleEnv = path.join(releaseRoot, '.env.example');
    if (fs.existsSync(devEnv)) {
      fs.copyFileSync(devEnv, userEnvPath);
    } else if (fs.existsSync(exampleEnv)) {
      fs.copyFileSync(exampleEnv, userEnvPath);
    }
  }
  return {
    sqlitePath: path.join(runtimeRoot, 'data', 'app.db'),
    qdrantStoragePath: path.join(runtimeRoot, 'data', 'qdrant'),
    uploadDir: path.join(runtimeRoot, 'storage', 'uploads'),
    envFile: userEnvPath,
  };
}

function getLogStream(runtimeRoot, filename) {
  const logDir = path.join(runtimeRoot, 'logs');
  fs.mkdirSync(logDir, { recursive: true });
  return fs.createWriteStream(path.join(logDir, filename), { flags: 'a' });
}

function isPortFree(port) {
  return new Promise((resolve) => {
    const server = net.createServer();
    server.once('error', () => resolve(false));
    server.once('listening', () => {
      server.close(() => resolve(true));
    });
    server.listen(port, BACKEND_HOST);
  });
}

async function pickFreePort(startPort, attempts = 30, exclude = new Set()) {
  for (let port = startPort; port < startPort + attempts; port += 1) {
    if (exclude.has(port)) continue;
    if (await isPortFree(port)) return port;
  }
  throw new Error(`No free local port found starting at ${startPort}`);
}

function startBackend(releaseRoot, runtimeRoot, paths) {
  const backendExe = path.join(releaseRoot, 'backend.exe');
  if (!fs.existsSync(backendExe)) {
    throw new Error(`Missing backend executable: ${backendExe}`);
  }

  const stdout = getLogStream(runtimeRoot, 'backend.out.log');
  const stderr = getLogStream(runtimeRoot, 'backend.err.log');

  backendProcess = spawn(backendExe, {
    cwd: runtimeRoot,
    env: {
      ...process.env,
      ENV_FILE: paths.envFile,
      APP_HOST: BACKEND_HOST,
      APP_PORT: String(backendPort),
      SQLITE_PATH: paths.sqlitePath,
      UPLOAD_DIR: paths.uploadDir,
      QDRANT_URL: `http://${BACKEND_HOST}:${qdrantHttpPort}`,
    },
    windowsHide: true,
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  backendProcess.stdout.pipe(stdout);
  backendProcess.stderr.pipe(stderr);
  backendProcess.once('exit', (code) => {
    stdout.write(`Backend exited with code ${code}\n`);
    backendProcess = null;
  });
}

function startQdrant(releaseRoot, runtimeRoot, paths) {
  const qdrantExe = path.join(releaseRoot, 'qdrant', 'qdrant.exe');
  if (!fs.existsSync(qdrantExe)) {
    throw new Error(`Missing Qdrant executable: ${qdrantExe}`);
  }

  const stdout = getLogStream(runtimeRoot, 'qdrant.out.log');
  const stderr = getLogStream(runtimeRoot, 'qdrant.err.log');

  qdrantProcess = spawn(qdrantExe, [], {
    cwd: runtimeRoot,
    env: {
      ...process.env,
      QDRANT__STORAGE__STORAGE_PATH: paths.qdrantStoragePath,
      QDRANT__SERVICE__HOST: BACKEND_HOST,
      QDRANT__SERVICE__HTTP_PORT: String(qdrantHttpPort),
      QDRANT__SERVICE__GRPC_PORT: String(qdrantGrpcPort),
    },
    windowsHide: true,
    stdio: ['ignore', 'pipe', 'pipe'],
  });

  ownsQdrant = true;
  qdrantProcess.stdout.pipe(stdout);
  qdrantProcess.stderr.pipe(stderr);
  qdrantProcess.once('exit', (code) => {
    stdout.write(`Qdrant exited with code ${code}\n`);
    qdrantProcess = null;
    ownsQdrant = false;
  });
}

function waitForHttp(pathname, port, timeoutMs = 15000) {
  const start = Date.now();

  return new Promise((resolve, reject) => {
    const check = () => {
      const req = http.get(
        {
          hostname: BACKEND_HOST,
          port,
          path: pathname,
          timeout: 1000,
        },
        (res) => {
          res.resume();
          if (res.statusCode && res.statusCode >= 200 && res.statusCode < 500) {
            resolve();
            return;
          }
          retry();
        },
      );

      req.on('error', retry);
      req.on('timeout', () => {
        req.destroy();
        retry();
      });
    };

    const retry = () => {
      if (Date.now() - start > timeoutMs) {
        reject(new Error(`${pathname} on port ${port} did not become ready in time`));
        return;
      }
      setTimeout(check, 400);
    };

    check();
  });
}

async function ensureQdrant(releaseRoot, runtimeRoot, paths) {
  const used = new Set([backendPort]);
  qdrantHttpPort = await pickFreePort(DEFAULT_QDRANT_HTTP_PORT, 30, used);
  used.add(qdrantHttpPort);
  qdrantGrpcPort = await pickFreePort(DEFAULT_QDRANT_GRPC_PORT, 30, used);

  startQdrant(releaseRoot, runtimeRoot, paths);
  await waitForHttp('/readyz', qdrantHttpPort, 20000);
}

function waitForBackend(timeoutMs = 15000) {
  return waitForHttp('/api/health', backendPort, timeoutMs);
}

function contentType(filePath) {
  const ext = path.extname(filePath).toLowerCase();
  const types = {
    '.html': 'text/html; charset=utf-8',
    '.js': 'text/javascript; charset=utf-8',
    '.css': 'text/css; charset=utf-8',
    '.json': 'application/json; charset=utf-8',
    '.png': 'image/png',
    '.jpg': 'image/jpeg',
    '.jpeg': 'image/jpeg',
    '.svg': 'image/svg+xml',
    '.ico': 'image/x-icon',
    '.woff': 'font/woff',
    '.woff2': 'font/woff2',
  };
  return types[ext] || 'application/octet-stream';
}

function proxyApi(req, res) {
  const headers = { ...req.headers, host: `${BACKEND_HOST}:${backendPort}` };
  let upstreamRes = null;

  const proxyReq = http.request(
    {
      hostname: BACKEND_HOST,
      port: backendPort,
      path: req.url,
      method: req.method,
      headers,
    },
    (proxyRes) => {
      upstreamRes = proxyRes;
      res.writeHead(proxyRes.statusCode || 502, proxyRes.headers);
      if (typeof res.flushHeaders === 'function') {
        res.flushHeaders();
      }
      proxyRes.pipe(res);
    },
  );

  const abortUpstream = () => {
    if (!proxyReq.destroyed) {
      proxyReq.destroy();
    }
    if (upstreamRes && !upstreamRes.destroyed) {
      upstreamRes.destroy();
    }
  };

  req.on('aborted', abortUpstream);
  res.on('close', () => {
    if (!res.writableEnded) {
      abortUpstream();
    }
  });

  proxyReq.on('error', (err) => {
    if (res.writableEnded || res.destroyed) return;
    if (!res.headersSent) {
      res.writeHead(502, { 'content-type': 'text/plain; charset=utf-8' });
      res.end(`Backend proxy failed: ${err.message}`);
    } else {
      res.end();
    }
  });

  req.pipe(proxyReq);
}

function startStaticServer(releaseRoot) {
  const frontendRoot = path.join(releaseRoot, 'frontend');
  const indexFile = path.join(frontendRoot, 'index.html');
  if (!fs.existsSync(indexFile)) {
    throw new Error(`Missing frontend build: ${indexFile}`);
  }

  staticServer = http.createServer((req, res) => {
    if (req.url && req.url.startsWith('/api/')) {
      proxyApi(req, res);
      return;
    }

    const requestUrl = new URL(req.url || '/', 'http://localhost');
    let relativePath = decodeURIComponent(requestUrl.pathname);
    if (relativePath === '/') relativePath = '/index.html';

    const candidate = path.normalize(path.join(frontendRoot, relativePath));
    const safeRoot = path.normalize(frontendRoot + path.sep);
    const filePath = candidate.startsWith(safeRoot) ? candidate : indexFile;
    const finalPath = fs.existsSync(filePath) && fs.statSync(filePath).isFile() ? filePath : indexFile;

    res.writeHead(200, { 'content-type': contentType(finalPath) });
    fs.createReadStream(finalPath).pipe(res);
  });

  return new Promise((resolve) => {
    staticServer.listen(0, BACKEND_HOST, () => {
      const address = staticServer.address();
      resolve(`http://${BACKEND_HOST}:${address.port}`);
    });
  });
}

function getAppIconPath() {
  const candidates = app.isPackaged
    ? [
        path.join(process.resourcesPath, 'assets', 'icon.ico'),
        path.join(process.resourcesPath, 'assets', 'icon.png'),
      ]
    : [
        path.join(__dirname, 'assets', 'icon.ico'),
        path.join(__dirname, 'assets', 'icon.png'),
      ];
  for (const p of candidates) {
    if (fs.existsSync(p)) return p;
  }
  return undefined;
}

function createWindow(url) {
  Menu.setApplicationMenu(null);

  mainWindow = new BrowserWindow({
    width: 1366,
    height: 820,
    minWidth: 1120,
    minHeight: 700,
    title: 'EHS 合规智审',
    icon: getAppIconPath(),
    backgroundColor: '#f3f6fa',
    autoHideMenuBar: true,
    webPreferences: {
      contextIsolation: true,
      nodeIntegration: false,
      sandbox: true,
    },
  });

  mainWindow.loadURL(url);
}

async function boot() {
  const releaseRoot = getReleaseRoot();
  const runtimeRoot = getRuntimeRoot();
  const paths = ensureRuntimeLayout(releaseRoot, runtimeRoot);

  backendPort = await pickFreePort(DEFAULT_BACKEND_PORT, 30);
  await ensureQdrant(releaseRoot, runtimeRoot, paths);
  startBackend(releaseRoot, runtimeRoot, paths);
  await waitForBackend();
  const frontendUrl = await startStaticServer(releaseRoot);
  createWindow(frontendUrl);
}

function shutdown() {
  if (staticServer) {
    staticServer.close();
    staticServer = null;
  }
  if (backendProcess) {
    backendProcess.kill();
    backendProcess = null;
  }
  if (qdrantProcess && ownsQdrant) {
    qdrantProcess.kill();
    qdrantProcess = null;
    ownsQdrant = false;
  }
}

const gotSingleInstanceLock = app.requestSingleInstanceLock();
if (!gotSingleInstanceLock) {
  app.quit();
} else {
  app.on('second-instance', () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.focus();
    }
  });

  app.whenReady().then(() => {
    boot().catch((err) => {
      const runtimeRoot = getRuntimeRoot();
      const log = getLogStream(runtimeRoot, 'desktop.err.log');
      log.write(`${new Date().toISOString()} ${err.stack || err.message}\n`);
      dialog.showErrorBox('启动失败', `${err.message}\n\n请查看日志目录：${path.join(runtimeRoot, 'logs')}`);
      app.quit();
    });
  });
}

app.on('activate', () => {
  if (BrowserWindow.getAllWindows().length === 0 && mainWindow) {
    mainWindow.show();
  }
});

app.on('before-quit', shutdown);
app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') app.quit();
});

process.on('uncaughtException', (err) => {
  try {
    const runtimeRoot = getRuntimeRoot();
    const log = getLogStream(runtimeRoot, 'desktop.err.log');
    log.write(`${new Date().toISOString()} ${err.stack || err.message}\n`);
  } catch {
    // Ignore logging errors during fatal crash.
  }
});

process.env.ELECTRON_DISABLE_SECURITY_WARNINGS = 'true';

module.exports = {
  getReleaseRoot,
  getRuntimeRoot,
  contentType,
  pathToFileURL,
};
