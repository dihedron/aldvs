# Builds the Windows installer of aldvs with WiX (dotnet tool install --global wix).
#   build-msi.ps1 -Src DIR -Arch x64|arm64 -Version 0.8.0 -Out aldvs.msi
# DIR is the unpacked Windows archive: aldvs.exe, LICENSE, NOTICE.md, docs\aldvs-manual.pdf.
param(
	[Parameter(Mandatory)] [string] $Src,
	[Parameter(Mandatory)] [ValidateSet('x64', 'arm64')] [string] $Arch,
	[Parameter(Mandatory)] [string] $Version,
	[Parameter(Mandatory)] [string] $Out
)
$ErrorActionPreference = 'Stop'
# an MSI version is numbers only: v0.8.0-rc.1 becomes 0.8.0
$numeric = ($Version -replace '^v', '') -replace '[-+].*$', ''
if ($numeric -notmatch '^\d+\.\d+\.\d+$') { throw "not a version: $Version" }
wix build -arch $Arch -d "Version=$numeric" -d "Src=$Src" -o $Out "$PSScriptRoot\aldvs.wxs"
if ($LASTEXITCODE -ne 0) { throw "wix build failed" }
