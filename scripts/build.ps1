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

Push-Location $root
try {
    $out = Join-Path $root 'webtop.exe'
    & $go build -trimpath -ldflags "-s -w -X main.version=$version" -o $out ./cmd/webtop
    if ($LASTEXITCODE -ne 0) { throw 'go build failed (webtop)' }
    Write-Host "built $out ($version)"

    if ($env:OS -eq 'Windows_NT') {
        # -H=windowsgui keeps a console window from flashing when the tray app is
        # double-clicked; it logs to %LOCALAPPDATA%\webtop\webtop-tray.log instead.
        $trayOut = Join-Path $root 'webtop-tray.exe'
        & $go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$version" -o $trayOut ./cmd/webtop-tray
        if ($LASTEXITCODE -ne 0) { throw 'go build failed (webtop-tray)' }
        Write-Host "built $trayOut ($version)"
    } else {
        Write-Host 'skipped webtop-tray (Windows-only)'
    }
} finally {
    Pop-Location
}
