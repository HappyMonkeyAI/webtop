$ErrorActionPreference = 'Stop'

$root = Split-Path -Parent $PSScriptRoot
$go = $null
$goCmd = Get-Command go -ErrorAction SilentlyContinue
if ($goCmd) {
    $go = $goCmd.Source
} else {
    $fallback = Join-Path $HOME 'go-sdk\go\bin\go.exe'
    if (Test-Path $fallback) {
        $go = $fallback
    } else {
        throw "Go not found. Install Go or add it to PATH (checked $fallback)."
    }
}

$version = 'dev'
try {
    $described = & git -C $root describe --tags --always --dirty 2>$null
    if ($LASTEXITCODE -eq 0 -and $described) { $version = $described.Trim() }
} catch { }

$out = Join-Path $root 'webtop.exe'
Push-Location $root
try {
    & $go build -trimpath -ldflags "-s -w -X main.version=$version" -o $out ./cmd/webtop
    if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
} finally {
    Pop-Location
}
Write-Host "built $out ($version)"
