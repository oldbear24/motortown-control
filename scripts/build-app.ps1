#Requires -Version 7
<#
.SYNOPSIS
  Builds the Windows app and the command line tool into dist/.
.EXAMPLE
  ./scripts/build-app.ps1 -Version 0.4.0
#>
param(
    [ValidatePattern('^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?$')]
    [string]$Version = '0.5.0-dev'
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true

$root = Split-Path $PSScriptRoot -Parent
$out = Join-Path $root 'dist'
New-Item -ItemType Directory -Force $out | Out-Null
$saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location $root
try {
    Push-Location web
    try {
        if (-not (Test-Path node_modules)) { npm ci --no-audit --no-fund }
        npm run build:app
    }
    finally { Pop-Location }
    # Icon, version and manifest of the program.
    Push-Location cmd/app
    try { go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --product-version $Version --file-version $Version } finally { Pop-Location }

    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = 'windows', 'amd64', '0'
    $flags = "-s -w -X main.version=$Version"
    go build -trimpath -tags desktop,production -ldflags "$flags -H=windowsgui" -o (Join-Path $out 'MotorTownFleet.exe') ./cmd/app
    go build -trimpath -ldflags $flags -o (Join-Path $out 'agent.exe') ./cmd/agent
}
finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $saved
    Pop-Location
}
$sums = 'MotorTownFleet.exe', 'agent.exe' | ForEach-Object {
    '{0}  {1}' -f (Get-FileHash (Join-Path $out $_) -Algorithm SHA256).Hash.ToLowerInvariant(), $_
}
[IO.File]::WriteAllText((Join-Path $out 'SHA256SUMS'), ($sums -join "`n") + "`n")
$sums
