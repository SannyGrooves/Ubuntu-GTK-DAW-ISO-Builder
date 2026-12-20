<#
.SYNOPSIS
  Builds the Windows package (the GUI exe, isobuilder-cli.exe, Build-Iso.ps1, README, FEATURES, screenshots,
  checksums) on Windows with PowerShell only. No bash, no zip.

.DESCRIPTION
  PowerShell port of packaging/windows/build-package.sh. It needs Go (the version in go.mod) and network access the
  first time (go-winres is fetched by "go run"). The name of the GUI exe comes from "outputfilename" in wails.json,
  so it keeps working if the app is renamed.

  Output: dist\<app>-<version>-windows-x64\  and  dist\<app>-<version>-windows-x64.zip (+ .zip.sha256)

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File packaging\windows\Build-Package.ps1
  powershell -ExecutionPolicy Bypass -File packaging\windows\Build-Package.ps1 -Version 0.2.0
#>
[CmdletBinding()]
param(
  [string] $Version = ""
)
$ErrorActionPreference = "Stop"
Set-StrictMode -Version 2.0

$root = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
Set-Location $root

function Test-Native([string] $What) {
  if ($LASTEXITCODE -ne 0) { throw "$What failed (exit $LASTEXITCODE)" }
}
function Write-Utf8Lf([string] $Path, [string] $Text) {
  [System.IO.File]::WriteAllText($Path, ($Text -replace "`r`n", "`n"), (New-Object System.Text.UTF8Encoding($false)))
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "Go is not on PATH. Install the version named in go.mod." }

$wails = Get-Content (Join-Path $root "wails.json") -Raw | ConvertFrom-Json
$base = [string] $wails.outputfilename
if (-not $base) { $base = "isobuilder" }
$app = "$base.exe"
$product = [string] $wails.info.productName
if (-not $product) { $product = "ISO Builder" }

if (-not $Version) {
  $Version = (& git describe --tags --always --dirty 2>$null)
  if ($LASTEXITCODE -ne 0 -or -not $Version) { $Version = "0.1.0-dev" }
}
$Version = $Version.TrimStart("v")
$commit = (& git rev-parse --short=12 HEAD 2>$null)
if ($LASTEXITCODE -ne 0 -or -not $commit) { $commit = "unknown" }
$numeric = "0.0.0"
if ($Version -match '^[0-9]+(\.[0-9]+){0,3}') { $numeric = $Matches[0] }

$name = "$base-$Version-windows-x64"
$dist = Join-Path $root "dist"
$out = Join-Path $dist $name
$zip = Join-Path $dist "$name.zip"
$winresVersion = "v0.3.3"

if (Test-Path $out) { Remove-Item $out -Recurse -Force }
if (Test-Path $zip) { Remove-Item $zip -Force }
New-Item -ItemType Directory -Force -Path (Join-Path $out "screenshots") | Out-Null

$syso = Join-Path $root "rsrc_windows_amd64.syso"
$oldGoos, $oldGoarch, $oldCgo = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
  # Icon, version info and the GUI manifest (DPI awareness, common controls v6). The .syso is picked up by
  # "go build" for windows/amd64 and removed again afterwards.
  & go run "github.com/tc-hib/go-winres@$winresVersion" simply --arch amd64 --out (Join-Path $root "rsrc") `
    --manifest gui --icon "packaging/windows/isobuilder-256.png" `
    --product-name $product --file-description $product `
    --original-filename $app --product-version $numeric --file-version $numeric
  Test-Native "go-winres"

  $ld = "-s -w -X isobuilder/internal/version.Version=$Version -X isobuilder/internal/version.Commit=$commit"
  $env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"

  & go build -trimpath -tags "desktop,production" -ldflags "-H windowsgui $ld" -o (Join-Path $out $app) .
  Test-Native "go build (desktop app)"
  if (Test-Path $syso) { Remove-Item $syso -Force }

  & go build -trimpath -ldflags $ld -o (Join-Path $out "isobuilder-cli.exe") ./cmd/isobuilder-cli
  Test-Native "go build (CLI)"
}
finally {
  if (Test-Path $syso) { Remove-Item $syso -Force }
  $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $oldGoos, $oldGoarch, $oldCgo
}

Copy-Item (Join-Path $root "Build-Iso.ps1") $out
Copy-Item (Join-Path $root "packaging\windows\README.md") (Join-Path $out "README.md")
Copy-Item (Join-Path $root "packaging\windows\FEATURES.md") (Join-Path $out "FEATURES.md")
Copy-Item (Join-Path $root "docs\licences.md") (Join-Path $out "LICENCES.md")
Copy-Item (Join-Path $root "marketing\screenshots\*.png") (Join-Path $out "screenshots")

$sums = foreach ($f in @($app, "isobuilder-cli.exe", "Build-Iso.ps1")) {
  "{0} *{1}" -f (Get-FileHash (Join-Path $out $f) -Algorithm SHA256).Hash.ToLower(), $f
}
Write-Utf8Lf (Join-Path $out "SHA256SUMS.txt") (($sums -join "`n") + "`n")

# Entry by entry, so the paths inside the zip use "/" (Windows PowerShell 5.1 would write "\").
Add-Type -AssemblyName System.IO.Compression
Add-Type -AssemblyName System.IO.Compression.FileSystem
$fs = [System.IO.File]::Open($zip, [System.IO.FileMode]::Create)
try {
  $za = New-Object System.IO.Compression.ZipArchive($fs, [System.IO.Compression.ZipArchiveMode]::Create)
  try {
    foreach ($file in Get-ChildItem $out -Recurse -File) {
      $entry = $file.FullName.Substring($dist.Length + 1).Replace("\", "/")
      [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($za, $file.FullName, $entry,
        [System.IO.Compression.CompressionLevel]::Optimal) | Out-Null
    }
  }
  finally { $za.Dispose() }
}
finally { $fs.Dispose() }
Write-Utf8Lf "$zip.sha256" ("{0} *{1}`n" -f (Get-FileHash $zip -Algorithm SHA256).Hash.ToLower(), (Split-Path $zip -Leaf))

Write-Host "package: $zip"
Get-Content (Join-Path $out "SHA256SUMS.txt")
