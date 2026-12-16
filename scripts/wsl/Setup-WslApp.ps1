<#
.SYNOPSIS
  Installs the Linux packages ISO Builder needs into a WSL2 distro, as root through wsl.exe, so no
  sudo password is asked. It shows the plan first and changes nothing without -Yes.

.DESCRIPTION
  Runs scripts/wsl/setup.sh in the distro: first as a dry run (what is missing), then, with -Yes, for
  real as root. With -Build it then runs scripts/wsl/install.sh as your normal Linux user, which
  builds the app and puts it in your Start menu through WSLg.

  Windows PowerShell 5.1 and PowerShell 7 both work. Run it from the folder you cloned or unzipped
  inside the distro, for example \\wsl.localhost\Ubuntu-26.04\home\you\Ubuntu-GTK-DAW-ISO-Builder-main.

.EXAMPLE
  .\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04
  .\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04 -Yes
  .\scripts\wsl\Setup-WslApp.ps1 -Distro Ubuntu-26.04 -Yes -Build
#>
[CmdletBinding()]
param(
  [string] $Distro = "",
  [switch] $Yes,
  [switch] $Build,
  [switch] $RuntimeOnly
)
$ErrorActionPreference = "Stop"

# Runs wsl.exe and returns only its exit code. The program's own output goes to the console;
# if it were left in the pipeline it would become part of the return value.
function Invoke-Wsl([string[]] $WslArgs) {
  & wsl.exe @WslArgs | Out-Host
  return [int] $LASTEXITCODE
}

$distroArgs = @()
if ($Distro -ne "") { $distroArgs = @("-d", $Distro) }

$scriptDir = $PSScriptRoot
$linuxSetup = (& wsl.exe @distroArgs --exec wslpath -a "$scriptDir\setup.sh" | Out-String).Trim()
$linuxInstall = (& wsl.exe @distroArgs --exec wslpath -a "$scriptDir\install.sh" | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or -not $linuxSetup.StartsWith("/")) {
  Write-Host "Could not find the distro or convert the script path. Run 'wsl -l -v' and pass -Distro <name>."
  exit 2
}
if ($linuxSetup.StartsWith("/mnt/")) {
  Write-Host "This folder is on a Windows drive ($linuxSetup). Clone or unzip the project inside the distro's Linux home first."
  exit 2
}

$extra = @()
if ($RuntimeOnly) { $extra += "--runtime-only" }

Write-Host "== Plan (nothing is changed yet) =="
$code = Invoke-Wsl ($distroArgs + @("--exec", "bash", $linuxSetup, "--dry-run") + $extra)
if ($code -ne 0) { Write-Host "The dry run failed (exit $code)."; exit $code }

if (-not $Yes) {
  Write-Host ""
  Write-Host "Nothing was installed. To install the packages above as root in the distro, run again with -Yes."
  exit 0
}

Write-Host ""
Write-Host "== Installing as root =="
$code = Invoke-Wsl ($distroArgs + @("-u", "root", "--exec", "bash", $linuxSetup) + $extra)
if ($code -ne 0) { Write-Host "Setup failed (exit $code)."; exit $code }

if ($Build) {
  Write-Host ""
  Write-Host "== Building and installing the app for your Linux user =="
  $code = Invoke-Wsl ($distroArgs + @("--exec", "bash", $linuxInstall))
  if ($code -ne 0) { Write-Host "Build failed (exit $code)."; exit $code }
}
Write-Host ""
Write-Host "Done. Check the machine with:  wsl $($distroArgs -join ' ') -- ~/.local/bin/isobuilder-cli preflight"
exit 0
