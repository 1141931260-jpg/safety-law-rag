$ErrorActionPreference = "Stop"

$ScriptRoot = Split-Path -Parent $MyInvocation.MyCommand.Path
$DesktopRoot = Resolve-Path (Join-Path $ScriptRoot "..")
$DistRoot = Join-Path $DesktopRoot "dist-win"
$UnpackedRoot = Join-Path $DistRoot "win-unpacked"
$ZipPath = Join-Path $DistRoot "safety-law-rag-windows.zip"

if (-not (Test-Path $UnpackedRoot)) {
  throw "Unpacked app not found: $UnpackedRoot"
}

$desktopFull = [System.IO.Path]::GetFullPath($DesktopRoot).TrimEnd('\') + '\'
$zipFull = [System.IO.Path]::GetFullPath($ZipPath)
if (-not $zipFull.StartsWith($desktopFull, [System.StringComparison]::OrdinalIgnoreCase)) {
  throw "Refusing to write zip outside desktop workspace: $zipFull"
}

if (Test-Path $ZipPath) {
  Remove-Item -LiteralPath $ZipPath -Force
}

Write-Host "Creating zip package..."
$items = Get-ChildItem -LiteralPath $UnpackedRoot -Force
Compress-Archive -Path $items.FullName -DestinationPath $ZipPath -CompressionLevel Optimal
if (-not (Test-Path $ZipPath)) {
  throw "Zip package was not created: $ZipPath"
}
Write-Host "Zip package created at: $ZipPath"
