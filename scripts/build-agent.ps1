#Requires -Version 7
<#
.SYNOPSIS
  Builds the Windows agent: a command line program and a windowed tray program.
.EXAMPLE
  ./scripts/build-agent.ps1 -Version 0.1.0
#>
param(
    [ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$')]
    [string]$Version = '0.1.0-dev'
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

$root = Split-Path $PSScriptRoot -Parent
$out = Join-Path $root 'dist'
New-Item -ItemType Directory -Force $out | Out-Null

$saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $root
try {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = 'windows', 'amd64', '0'
    $flags = "-s -w -X main.version=$Version"
    go build -trimpath -ldflags $flags -o (Join-Path $out 'agent.exe') ./cmd/agent
    go build -trimpath -ldflags "$flags -H=windowsgui -X main.defaultCommand=tray" -o (Join-Path $out 'MotorTownFleetAgent.exe') ./cmd/agent
}
finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $saved
    Pop-Location
}

$sums = 'agent.exe', 'MotorTownFleetAgent.exe' | ForEach-Object {
    '{0}  {1}' -f (Get-FileHash (Join-Path $out $_) -Algorithm SHA256).Hash.ToLowerInvariant(), $_
}
[IO.File]::WriteAllText((Join-Path $out 'SHA256SUMS'), ($sums -join "`n") + "`n")
$sums
