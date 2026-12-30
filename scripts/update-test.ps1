#Requires -Version 7
<#
.SYNOPSIS
  Tests the automatic update with real programs: version 0.9.0 finds 0.9.1 on a server,
  replaces itself and starts again. All data is temporary. It takes about a minute.
.PARAMETER Window
  Tests the app with its real window. This shows windows, so it is meant for CI. Without
  it, the same program runs without a window.
#>
param([switch]$Window)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path $PSScriptRoot -Parent
$work = Join-Path ([IO.Path]::GetTempPath()) "fleet-update-$([guid]::NewGuid().ToString('N'))"
$public, $folder = "$work\public", "$work\app"
New-Item -ItemType Directory "$public\download", $folder, "$work\build" | Out-Null
$port, $udp, $page = 18092, 43332, 18093
$api = "http://localhost:$port/api"
$names = 'PB_DATA_DIR', 'APP_HTTP_ADDR', 'APP_PUBLIC_URL', 'APP_PUBLIC_DIR', 'MTFLEET_AGENT_DIR'
$saved = @{}; $names | ForEach-Object { $saved[$_] = [Environment]::GetEnvironmentVariable($_) }
$server = $null
$program = "$folder\MotorTownFleet.exe"

function Step($text) { Write-Host "- $text" }
function Wait-Until($what, [scriptblock]$test, $seconds = 40) {
    $end = (Get-Date).AddSeconds($seconds)
    while ((Get-Date) -lt $end) { try { $r = & $test; if ($r) { return $r } } catch { }; Start-Sleep -Milliseconds 300 }
    throw "Timeout: $what"
}
function Get-App { Get-Process -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $program } }
function Stop-App { Get-App | ForEach-Object { $_.Kill(); $_.WaitForExit() } }
function Get-AppStatus { Get-Content "$work\agent\status.json" -Raw | ConvertFrom-Json }
function Start-App([string[]]$options) {
    Copy-Item "$work\build\0.9.0.exe" $program -Force
    $arguments = $options + $(if (-not $Window) { '--port', $page })
    if ($arguments) { Start-Process $program $arguments -WindowStyle $(if ($Window) { 'Normal' } else { 'Hidden' }) } else { Start-Process $program }
    Wait-Until 'version 0.9.0 is running' { (Get-AppStatus).version -eq '0.9.0' -and (Get-AppStatus).connection -eq 'online' } | Out-Null
}
function Assert-Updated {
    Wait-Until 'version 0.9.1 is running' { $s = Get-AppStatus; $s.version -eq '0.9.1' -and $s.connection -eq 'online' -and (Get-App).Id -eq $s.pid } | Out-Null
    if ((Get-FileHash $program).Hash -ne (Get-FileHash "$work\build\0.9.1.exe").Hash) { throw 'The program file is not the new one.' }
    Wait-Until 'the old version is removed' { @(Get-ChildItem $folder).Count -eq 1 } | Out-Null
    if (@(Get-App).Count -ne 1) { throw "$(@(Get-App).Count) instances are running." }
}
try {
    Step 'Building two versions with a key for this test'
    Push-Location $root
    try {
        go build -o "$work\sign.exe" ./cmd/sign-update
        $key = & "$work\sign.exe" --generate "$work\key"
        $tags, $gui = $(if ($Window) { @('-tags', 'desktop,production'), ' -H=windowsgui' } else { @(), '' })
        $jobs = @('server', 'agent', 'telemetry-fixture' | ForEach-Object { , @('build', '-o', "$work\$_.exe", "./cmd/$_") })
        $jobs += '0.9.0', '0.9.1' | ForEach-Object {
            , (@('build') + $tags + @('-ldflags', "-X main.version=$_ -X main.pace=test -X github.com/oldbear24/motortown-control/internal/agent/update.publicKey=$key$gui", '-o', "$work\build\$_.exe", './cmd/app'))
        }
        $jobs | ForEach-Object -ThrottleLimit 3 -Parallel { Set-Location $using:root; & go @_; if ($LASTEXITCODE) { throw "go $_ failed" } }
    }
    finally { Pop-Location }
    '<html></html>' | Set-Content "$public\index.html"

    $env:PB_DATA_DIR, $env:APP_HTTP_ADDR, $env:APP_PUBLIC_URL = "$work\data", "127.0.0.1:$port", "http://localhost:$port"
    $env:APP_PUBLIC_DIR, $env:MTFLEET_AGENT_DIR = $public, "$work\agent"
    'update test password' | & "$work\server.exe" create-user update@example.test Update 2>$null | Out-Null
    $server = Start-Process "$work\server.exe" 'serve' -PassThru -WindowStyle Hidden -RedirectStandardOutput "$work\server.log" -RedirectStandardError "$work\server.err"
    Wait-Until 'server health' { (Invoke-RestMethod "$api/fleet/v1/health").status -eq 'ok' } | Out-Null
    $json = @{ ContentType = 'application/json'; Method = 'Post' }
    $login = Invoke-RestMethod "$api/collections/users/auth-with-password" @json -Body '{"identity":"update@example.test","password":"update test password"}'
    $auth = @{ Authorization = "Bearer $($login.token)" }
    $company = (Invoke-RestMethod "$api/fleet/v1/companies" @json -Headers $auth -Body '{"name":"Update test"}').id
    $code = (Invoke-RestMethod "$api/fleet/v1/pairing/codes" @json -Headers $auth -Body "{`"company`":`"$company`"}").code
    & "$work\agent.exe" set port $udp | Out-Null
    $code | & "$work\agent.exe" pair --server "http://localhost:$port" --name 'Update PC' | Out-Null

    Step 'A foreign signature is refused'
    & "$work\sign.exe" --generate "$work\foreign" | Out-Null
    Copy-Item "$work\build\0.9.1.exe" "$public\download\MotorTownFleet.exe"
    & "$work\sign.exe" --version 0.9.1 --key "$work\foreign" --out "$public\download\update.json" "$public\download\MotorTownFleet.exe"
    Start-App '--background'
    Wait-Until 'the refusal in the log' { Select-String -Path "$work\agent\app.log" -Pattern 'not signed by the project' -Quiet } | Out-Null
    if ((Get-AppStatus).version -ne '0.9.0' -or @(Get-ChildItem $folder).Count -ne 1) { throw 'Something was installed.' }

    Step 'Nothing is replaced during a drive'
    $drive = Start-Process "$work\telemetry-fixture.exe" "--target 127.0.0.1:$udp --duration 8s --vehicle 2" -PassThru -WindowStyle Hidden
    Wait-Until 'telemetry' { (Get-AppStatus).gameState -eq 'receiving' } | Out-Null
    & "$work\sign.exe" --version 0.9.1 --key "$work\key" --out "$public\download\update.json" "$public\download\MotorTownFleet.exe"
    while (-not $drive.HasExited) {
        if ((Get-AppStatus).version -ne '0.9.0' -or (Test-Path "$folder\MotorTownFleet.new.exe")) { throw 'The drive was interrupted.' }
        Start-Sleep -Milliseconds 300
    }
    Step 'The app replaces itself after the drive'
    Assert-Updated
    $live = Wait-Until 'the drive on the server' { (Invoke-RestMethod "$api/collections/live_vehicle_states/records" -Headers $auth).items | Select-Object -First 1 }
    Wait-Until 'the drive is complete' { (Invoke-RestMethod "$api/collections/sessions/records" -Headers $auth).items[0].endReason -eq 'agent' } | Out-Null
    "  recorded: $($live.vehicleRef.name)" | Write-Host
    if ($Window -and (Get-App).MainWindowHandle -ne 0) { throw 'The app opened a window by itself.' }
    Stop-App

    Step 'The previous version, started by accident, starts the new one'
    Remove-Item "$work\agent\status.json"
    Copy-Item "$work\build\0.9.0.exe" "$folder\MotorTownFleet.old.exe"
    $arguments = @('--background') + $(if (-not $Window) { '--port', $page })
    Start-Process "$folder\MotorTownFleet.old.exe" $arguments -WindowStyle Hidden
    Assert-Updated
    if (Get-Process -Name 'MotorTownFleet.old' -ErrorAction SilentlyContinue | Where-Object { $_.Path -like "$folder*" }) { throw 'The previous version is still running.' }
    Stop-App

    if ($Window) {
        Step 'With an open window, the app waits until it is closed'
        Start-App
        Wait-Until 'the new version is loaded' { Test-Path "$folder\MotorTownFleet.new.exe" } | Out-Null
        Start-Sleep 4
        if ((Get-AppStatus).version -ne '0.9.0') { throw 'The app closed a window that was in use.' }
        (Get-App).CloseMainWindow() | Out-Null
        Assert-Updated
    }
    else {
        Step 'With an open window, the app waits for the button'
        Start-App '--window-open'
        $local = "http://127.0.0.1:$page/local"
        Wait-Until 'the new version is ready' { (Invoke-RestMethod "$local/state").update.phase -eq 'ready' } | Out-Null
        Start-Sleep 3
        if ((Get-AppStatus).version -ne '0.9.0') { throw 'The app did not wait.' }
        Invoke-RestMethod "$local/update/restart" -Method Post -Headers @{ 'X-Fleet-App' = '1' } | Out-Null
        Assert-Updated
    }
    Write-Host 'Update test passed.' -ForegroundColor Green
}
catch {
    Get-Content "$work\server.err", "$work\agent\app.log" -ErrorAction SilentlyContinue | Select-Object -Last 30 | Write-Host
    throw
}
finally {
    Stop-App
    if ($server -and -not $server.HasExited) { $server.Kill(); $server.WaitForExit() }
    $names | ForEach-Object { [Environment]::SetEnvironmentVariable($_, $saved[$_]) }
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
