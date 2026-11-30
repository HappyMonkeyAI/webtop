param(
    [string]$Exe = (Join-Path (Split-Path -Parent $PSScriptRoot) 'webtop.exe'),
    [string]$Config = (Join-Path (Split-Path -Parent $PSScriptRoot) 'webtop.json'),
    [string]$TaskName = 'webtop'
)

$ErrorActionPreference = 'Stop'

if (-not (Test-Path $Exe)) { throw "webtop.exe not found at $Exe. Run scripts/build.ps1 first." }
if (-not (Test-Path $Config)) { throw "config not found at $Config. Copy webtop.example.json first." }

$action = New-ScheduledTaskAction -Execute $Exe -Argument "-config `"$Config`"" -WorkingDirectory (Split-Path -Parent $Exe)
$trigger = New-ScheduledTaskTrigger -AtLogOn
$settings = New-ScheduledTaskSettingsSet `
    -AllowStartIfOnBatteries `
    -DontStopIfGoingOnBatteries `
    -ExecutionTimeLimit ([TimeSpan]::Zero) `
    -RestartCount 3 `
    -RestartInterval (New-TimeSpan -Minutes 1)

Register-ScheduledTask -TaskName $TaskName -Action $action -Trigger $trigger -Settings $settings -RunLevel Limited -Force | Out-Null
Write-Host "registered task '$TaskName' (starts at logon, runs as the current user)"
Write-Host "start now:  Start-ScheduledTask -TaskName $TaskName"
Write-Host "remove:     Unregister-ScheduledTask -TaskName $TaskName -Confirm:`$false"
