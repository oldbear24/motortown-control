#Requires -Version 7
<#
.SYNOPSIS
  Tests the whole path on this PC with separate programs: synthetic UDP packets in the
  game's native format -> agent -> server -> live record. The game is not needed, and
  all data is temporary. It takes about 20 seconds.
.PARAMETER Replay
  Sends a recording made by "agent capture" instead of synthetic packets, in real time,
  and shows the trip that the server calculates from it.
.PARAMETER App
  Path of MotorTownFleet.exe. Tests the app with its real window instead of the command
  line. This shows a window, so it is meant for CI.
.PARAMETER Screenshot
  File for a picture of the screen while the app is running.
#>
param([string]$App, [string]$Screenshot, [string]$Replay)
if ($App) { $App = (Resolve-Path $App).Path }
if ($Replay) { $Replay = (Resolve-Path $Replay).Path }
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = Split-Path $PSScriptRoot -Parent
$work = Join-Path ([IO.Path]::GetTempPath()) "fleet-smoke-$([guid]::NewGuid().ToString('N'))"
New-Item -ItemType Directory $work | Out-Null
$port, $udp = 18091, 43331
$api = "http://localhost:$port/api"
$server = $agent = $null
$names = 'PB_DATA_DIR', 'APP_HTTP_ADDR', 'APP_PUBLIC_URL', 'APP_PUBLIC_DIR', 'MTFLEET_AGENT_DIR'
$saved = @{}; $names | ForEach-Object { $saved[$_] = [Environment]::GetEnvironmentVariable($_) }

function Step($text) { Write-Host "- $text" }
function Wait-Until($what, [scriptblock]$test, $seconds = 20) {
    $end = (Get-Date).AddSeconds($seconds)
    while ((Get-Date) -lt $end) { try { $r = & $test; if ($r) { return $r } } catch { }; Start-Sleep -Milliseconds 300 }
    throw "Timeout: $what"
}
try {
    Step 'Building'
    Push-Location $root
    try {
        foreach ($c in 'server', 'agent', 'telemetry-fixture') { go build -o "$work\$c.exe" "./cmd/$c" }
    }
    finally { Pop-Location }

    $env:PB_DATA_DIR, $env:APP_HTTP_ADDR, $env:APP_PUBLIC_URL = "$work\data", "127.0.0.1:$port", "http://localhost:$port"
    $env:APP_PUBLIC_DIR, $env:MTFLEET_AGENT_DIR = "$work\none", "$work\agent"
    'smoke test password' | & "$work\server.exe" create-user smoke@example.test Smoke 2>$null | Out-Null
    $server = Start-Process "$work\server.exe" 'serve' -PassThru -WindowStyle Hidden -RedirectStandardOutput "$work\server.log" -RedirectStandardError "$work\server.err"
    Wait-Until 'server health' { (Invoke-RestMethod "$api/fleet/v1/health").status -eq 'ok' } | Out-Null

    Step 'Creating an organization and pairing the agent'
    $json = @{ ContentType = 'application/json'; Method = 'Post' }
    $login = Invoke-RestMethod "$api/collections/users/auth-with-password" @json -Body '{"identity":"smoke@example.test","password":"smoke test password"}'
    $auth = @{ Authorization = "Bearer $($login.token)" }
    $company = (Invoke-RestMethod "$api/fleet/v1/companies" @json -Headers $auth -Body '{"name":"Smoke test"}').id
    $code = (Invoke-RestMethod "$api/fleet/v1/pairing/codes" @json -Headers $auth -Body "{`"company`":`"$company`"}").code
    & "$work\agent.exe" set port $udp | Out-Null
    $code | & "$work\agent.exe" pair --server "http://localhost:$port" --name 'Smoke PC' | Out-Null
    if (Select-String -Path "$work\agent\*" -Pattern 'mtfa_' -Quiet) { throw 'The credential is stored in plain text.' }

    Step 'Sending synthetic packets in the native format'
    $agent = if ($App) { Start-Process $App -PassThru }
    else { Start-Process "$work\agent.exe" 'run' -PassThru -WindowStyle Hidden -RedirectStandardError "$work\agent.err" }
    Wait-Until 'agent status' { (& "$work\agent.exe" status) -match 'online' } | Out-Null
    if ($Replay) { & "$work\telemetry-fixture.exe" --target "127.0.0.1:$udp" --replay $Replay | Out-Null }
    else { & "$work\telemetry-fixture.exe" --target "127.0.0.1:$udp" --duration $(if ($App) { '12s' } else { '6s' }) --vehicle 2 | Out-Null }
    $live = Wait-Until 'live record' { (Invoke-RestMethod "$api/collections/live_vehicle_states/records" -Headers $auth).items | Select-Object -First 1 }
    if ($live.source -ne 'native_udp' -or $null -eq $live.position -or $null -eq $live.metrics.coolantTempC -or $live.metrics.trailerCount -ne 1) {
        throw "Unexpected live record: $($live | ConvertTo-Json -Depth 5 -Compress)"
    }
    "  {0}: {1} km/h, coolant {2} C, fuel {3} L, protocol {4}" -f $live.vehicleRef.name, $live.metrics.speedKmh, $live.metrics.coolantTempC, $live.metrics.fuelL, $live.metrics.protocolVersion | Write-Host

    if ($Replay) {
        Step 'Waiting for the trip'
        $trip = Wait-Until 'trip' { (Invoke-RestMethod "$api/collections/trips/records" -Headers $auth).items | Where-Object { $_.sampleCount -ge 55 } | Select-Object -First 1 } 40
        "  {0} m ({1}), odometer {2} m, {3} L of fuel, {4} s, highest speed {5} km/h, quality {6}" -f $trip.distanceM, $trip.distanceMethod, $trip.odometerDistanceM, $trip.fuelUsedL, $trip.durationS, $trip.maxSpeedKmh, ($trip.quality | ConvertTo-Json -Compress) | Write-Host
    }
    if ($App) {
        Step 'Checking the window'
        $agent.Refresh()
        if ($agent.MainWindowTitle -ne 'Motor Town Fleet') { throw "Unexpected window: '$($agent.MainWindowTitle)'" }
        $view = Get-Process msedgewebview2 -ErrorAction SilentlyContinue
        if (-not $view) { throw 'The interface did not start.' }
        if ($Screenshot) {
            Add-Type -AssemblyName System.Windows.Forms, System.Drawing
            $area = [Windows.Forms.Screen]::PrimaryScreen.Bounds
            $image = [Drawing.Bitmap]::new($area.Width, $area.Height)
            [Drawing.Graphics]::FromImage($image).CopyFromScreen($area.Location, [Drawing.Point]::Empty, $area.Size)
            $image.Save($Screenshot, [Drawing.Imaging.ImageFormat]::Png)
        }
        Step 'Closing the window keeps the recording'
        $agent.CloseMainWindow() | Out-Null
        Start-Sleep 2
        if ($agent.HasExited) { throw 'The app ended with its window.' }
        Step 'A second start does not run twice'
        $second = Start-Process $App -PassThru
        if (-not $second.WaitForExit(10000)) { $second.Kill(); throw 'Two instances are running.' }
    }
    Step 'Revoking the agent'
    $id = (Invoke-RestMethod "$api/collections/agents/records" -Headers $auth).items[0].id
    Invoke-RestMethod "$api/fleet/v1/agents/revoke" @json -Headers $auth -Body "{`"agentId`":`"$id`"}" | Out-Null
    Wait-Until 'revocation' { (& "$work\agent.exe" status) -match 'unauthorized' } | Out-Null
    Write-Host 'Smoke test passed.' -ForegroundColor Green
}
catch {
    Get-Content "$work\server.err", "$work\agent.err", "$work\agent\app.log" -ErrorAction SilentlyContinue | Select-Object -Last 20 | Write-Host
    throw
}
finally {
    foreach ($p in $agent, $server) { if ($p -and -not $p.HasExited) { $p.Kill(); $p.WaitForExit() } }
    $names | ForEach-Object { [Environment]::SetEnvironmentVariable($_, $saved[$_]) }
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
