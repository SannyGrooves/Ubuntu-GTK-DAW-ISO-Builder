<#
.SYNOPSIS
  Thin Windows wrapper over isobuilder-cli (brief section 13). The build itself runs in WSL2.

.DESCRIPTION
  Runs, in order: preflight, generate (shows the recipe; writes it only with -Confirm),
  check, then build. Every step uses the same project folder as the desktop app.

.EXAMPLE
  .\Build-Iso.ps1 -Project C:\Projects\studio -Confirm
  .\Build-Iso.ps1 -Project C:\Projects\studio -New -Iso D:\isos\ubuntu-24.04.5-desktop-amd64.iso -Name "Studio Desk" -Id studio-desk
#>
[CmdletBinding()]
param(
  [Parameter(Mandatory = $true)] [string] $Project,
  [switch] $New,
  [string] $Iso,
  [string] $Name,
  [string] $Id,
  [string] $Distro = "",
  [switch] $Confirm,
  [switch] $NoBootTest,
  [switch] $Simulate
)
$ErrorActionPreference = "Stop"
$cli = Join-Path $PSScriptRoot "isobuilder-cli.exe"
if (-not (Test-Path $cli)) { $cli = "isobuilder-cli.exe" }

function Invoke-Cli([string[]] $CliArgs) {
  if ($Distro -ne "") { $CliArgs += @("--distro", $Distro) }
  & $cli @CliArgs
  return $LASTEXITCODE
}

$code = Invoke-Cli @("preflight")
if ($code -ne 0) { Write-Host "Pre-flight failed (exit $code). Fix the items above and run again."; exit $code }

if ($New) {
  if (-not $Iso -or -not $Name -or -not $Id) { Write-Host "-New needs -Iso, -Name and -Id."; exit 2 }
  $code = Invoke-Cli @("new", "--project", $Project, "--iso", $Iso, "--name", $Name, "--id", $Id)
  if ($code -ne 0) { exit $code }
}

# generate and check take no --distro: they run on Windows only.
$genArgs = @("generate", "--project", $Project)
if ($Confirm) { $genArgs += "--confirm" }
& $cli @genArgs
$code = $LASTEXITCODE
if ($code -eq 13) { Write-Host "Recipe not written. Read it above, then run again with -Confirm."; exit 13 }
if ($code -ne 0) { exit $code }

$checkArgs = @("check", "--project", $Project)
if ($Simulate) { $checkArgs += "--simulate"; if ($Distro -ne "") { $checkArgs += @("--distro", $Distro) } }
& $cli @checkArgs
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

$buildArgs = @("build", "--project", $Project)
if ($NoBootTest) { $buildArgs += "--boot-test=false" }
$code = Invoke-Cli $buildArgs
switch ($code) {
  0  { Write-Host "ISO built and every check passed." }
  21 { Write-Host "ISO built, but a verification check failed. See verify.json." }
  22 { Write-Host "ISO built; some checks could not run (listed above). Nothing failed." }
  default { Write-Host "Build stopped (exit $code). Run 'isobuilder-cli diag --project $Project' for a diagnostics bundle." }
}
exit $code
