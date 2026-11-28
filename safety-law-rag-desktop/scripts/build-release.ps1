param(
  [switch]$IncludeDevData = $false
)

$ErrorActionPreference = "Stop"

$ScriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$DesktopRoot = Resolve-Path (Join-Path $ScriptRoot "..")
$RepoRoot = Resolve-Path (Join-Path $DesktopRoot "..")
$SourceRoot = Join-Path $RepoRoot "safety-law-rag"
$BackendRoot = Join-Path $SourceRoot "backend"
$FrontendRoot = Join-Path $SourceRoot "frontend"
$BuildRoot = Join-Path $DesktopRoot "build"
$FrontendBuildRoot = Join-Path $BuildRoot "frontend"
$ReleaseRoot = Join-Path $DesktopRoot "release"
$VendorRoot = Join-Path $DesktopRoot "vendor"
$QdrantVersion = if ($env:QDRANT_VERSION) { $env:QDRANT_VERSION } else { "v1.18.0" }
$QdrantAssetName = "qdrant-x86_64-pc-windows-msvc.zip"
$QdrantDownloadUrl = "https://github.com/qdrant/qdrant/releases/download/$QdrantVersion/$QdrantAssetName"
$QdrantVendorDir = Join-Path $VendorRoot "qdrant\$QdrantVersion"
$QdrantZipPath = Join-Path $QdrantVendorDir $QdrantAssetName
$QdrantExtractDir = Join-Path $QdrantVendorDir "extract"

function Assert-ChildPath {
  param(
    [Parameter(Mandatory = $true)][string]$Parent,
    [Parameter(Mandatory = $true)][string]$Child
  )
  $parentFull = [System.IO.Path]::GetFullPath($Parent).TrimEnd('\') + '\'
  $childFull = [System.IO.Path]::GetFullPath($Child)
  if (-not $childFull.StartsWith($parentFull, [System.StringComparison]::OrdinalIgnoreCase)) {
    throw "Refusing to operate outside desktop workspace: $childFull"
  }
}

function Remove-WorkspacePath {
  param([Parameter(Mandatory = $true)][string]$PathToRemove)
  Assert-ChildPath -Parent $DesktopRoot -Child $PathToRemove
  if (Test-Path $PathToRemove) {
    Remove-Item -LiteralPath $PathToRemove -Recurse -Force
  }
}

function Invoke-RobocopyChecked {
  param(
    [Parameter(Mandatory = $true)][string]$From,
    [Parameter(Mandatory = $true)][string]$To,
    [string[]]$ExtraArgs = @()
  )
  New-Item -ItemType Directory -Force -Path $To | Out-Null
  & robocopy $From $To /E @ExtraArgs | Out-Host
  if ($LASTEXITCODE -gt 7) {
    throw "robocopy failed with exit code $LASTEXITCODE"
  }
  $global:LASTEXITCODE = 0
}

function Ensure-QdrantBinary {
  New-Item -ItemType Directory -Force -Path $QdrantVendorDir | Out-Null

  if (-not (Test-Path $QdrantZipPath)) {
    Write-Host "Downloading Qdrant $QdrantVersion for Windows..."
    Invoke-WebRequest -Uri $QdrantDownloadUrl -OutFile $QdrantZipPath -UseBasicParsing
  }

  $qdrantExe = Get-ChildItem -Path $QdrantExtractDir -Recurse -Filter "qdrant.exe" -ErrorAction SilentlyContinue | Select-Object -First 1
  if (-not $qdrantExe) {
    Remove-WorkspacePath -PathToRemove $QdrantExtractDir
    New-Item -ItemType Directory -Force -Path $QdrantExtractDir | Out-Null
    Expand-Archive -LiteralPath $QdrantZipPath -DestinationPath $QdrantExtractDir -Force
    $qdrantExe = Get-ChildItem -Path $QdrantExtractDir -Recurse -Filter "qdrant.exe" | Select-Object -First 1
  }

  if (-not $qdrantExe) {
    throw "qdrant.exe not found in $QdrantZipPath"
  }

  $releaseQdrantDir = Join-Path $ReleaseRoot "qdrant"
  New-Item -ItemType Directory -Force -Path $releaseQdrantDir | Out-Null
  Copy-Item -LiteralPath $qdrantExe.FullName -Destination (Join-Path $releaseQdrantDir "qdrant.exe") -Force
}

if (-not (Test-Path $SourceRoot)) {
  throw "Source project not found: $SourceRoot"
}
if (-not (Test-Path $BackendRoot)) {
  throw "Backend project not found: $BackendRoot"
}
if (-not (Test-Path $FrontendRoot)) {
  throw "Frontend project not found: $FrontendRoot"
}

Write-Host "Preparing desktop release workspace..."
Remove-WorkspacePath -PathToRemove (Join-Path $FrontendBuildRoot "dist")
Remove-WorkspacePath -PathToRemove $ReleaseRoot

New-Item -ItemType Directory -Force -Path $FrontendBuildRoot | Out-Null
New-Item -ItemType Directory -Force -Path $ReleaseRoot | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $ReleaseRoot "data") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $ReleaseRoot "storage") | Out-Null
New-Item -ItemType Directory -Force -Path (Join-Path $ReleaseRoot "logs") | Out-Null

Ensure-QdrantBinary

Write-Host "Copying frontend source into isolated build folder..."
Invoke-RobocopyChecked -From $FrontendRoot -To $FrontendBuildRoot -ExtraArgs @(
  "/MIR",
  "/XD", "node_modules", "dist", ".vite",
  "/XF", "*.log", "tsconfig.tsbuildinfo"
)

Write-Host "Installing frontend dependencies in isolated build folder..."
Push-Location $FrontendBuildRoot
try {
  if ((Test-Path "package-lock.json") -and -not (Test-Path "node_modules")) {
    npm ci
  } elseif (Test-Path "node_modules") {
    npm install
  } else {
    npm install
  }
  npm run build
}
finally {
  Pop-Location
}

Write-Host "Copying frontend dist into release..."
Invoke-RobocopyChecked -From (Join-Path $FrontendBuildRoot "dist") -To (Join-Path $ReleaseRoot "frontend")

Write-Host "Building Go backend executable into release..."
Push-Location $BackendRoot
try {
  go build -mod=readonly -o (Join-Path $ReleaseRoot "backend.exe") ./cmd/server
}
finally {
  Pop-Location
}

$EnvSource = Join-Path $BackendRoot ".env"
$EnvExample = Join-Path $SourceRoot ".env.example"
if ($IncludeDevData) {
  Write-Host "Including local dev runtime data because -IncludeDevData was specified..."
  $BackendData = Join-Path $BackendRoot "data"
  if (Test-Path $BackendData) {
    Invoke-RobocopyChecked -From $BackendData -To (Join-Path $ReleaseRoot "data")
  }

  $BackendStorage = Join-Path $BackendRoot "storage"
  if (Test-Path $BackendStorage) {
    Invoke-RobocopyChecked -From $BackendStorage -To (Join-Path $ReleaseRoot "storage")
  }

  $QdrantData = Join-Path $SourceRoot "data\qdrant"
  if (Test-Path $QdrantData) {
    Invoke-RobocopyChecked -From $QdrantData -To (Join-Path $ReleaseRoot "data\qdrant")
  }

  if (Test-Path $EnvSource) {
    Copy-Item -LiteralPath $EnvSource -Destination (Join-Path $ReleaseRoot ".env") -Force
  }
} else {
  Write-Host "Clean release mode: skipping local dev data, uploads, and .env secrets."
}
if (Test-Path $EnvExample) {
  Copy-Item -LiteralPath $EnvExample -Destination (Join-Path $ReleaseRoot ".env.example") -Force
}

$ComposeFile = Join-Path $SourceRoot "docker-compose.yml"
if (Test-Path $ComposeFile) {
  Copy-Item -LiteralPath $ComposeFile -Destination (Join-Path $ReleaseRoot "docker-compose.yml") -Force
}

$ReadmeText = @(
  "safety-law-rag Windows Desktop",
  "",
  "Usage:",
  "1. Extract safety-law-rag-windows.zip.",
  "2. Double-click safety-law-rag.exe.",
  "3. The app starts bundled Qdrant and backend services automatically, then opens the desktop window.",
  "",
  "Notes:",
  "- Docker is not required.",
  "- First launch may be slower because antivirus software can scan the bundled executables.",
  "- The .env file stores model API configuration.",
  "- Logs are written to resources/release/logs."
) -join [Environment]::NewLine
Set-Content -LiteralPath (Join-Path $ReleaseRoot "README.txt") -Value $ReadmeText -Encoding UTF8

Write-Host ""
Write-Host "Release prepared at: $ReleaseRoot"
Write-Host "Run desktop app with: npm run start"
Write-Host "Build Windows exe with: npm run dist"
