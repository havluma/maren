# Install maren from GitHub releases (Windows).
#   irm https://raw.githubusercontent.com/havluma/maren/main/install.ps1 | iex
# Options: $env:MAREN_VERSION = "v0.3.0"; $env:MAREN_INSTALL_DIR = "C:\tools\maren"
$ErrorActionPreference = 'Stop'
$repo = 'havluma/maren'

$tag = $env:MAREN_VERSION
if (-not $tag) {
    try {
        $tag = (Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest").tag_name
    } catch {
        Write-Host "could not find a maren release."
        exit 1
    }
}

$v = $tag.TrimStart('v')
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$dir = if ($env:MAREN_INSTALL_DIR) { $env:MAREN_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\maren' }
New-Item -ItemType Directory -Force $dir | Out-Null

$tmp = Join-Path ([IO.Path]::GetTempPath()) "maren-$v"
Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force $tmp | Out-Null
$zip = Join-Path $tmp 'maren.zip'
$got = $null
try {
    Invoke-WebRequest "https://github.com/$repo/releases/download/$tag/maren_${v}_windows_$arch.zip" -OutFile $zip
    Expand-Archive $zip -DestinationPath (Join-Path $tmp 'maren') -Force
    $got = Join-Path $tmp 'maren\maren.exe'
} catch { }
if (-not $got -or -not (Test-Path $got)) {
    Write-Host "no release archive for $tag (windows/$arch)"
    exit 1
}

# A running maren.exe cannot be overwritten, only renamed: the old one is
# moved aside first.
$maren = Join-Path $dir 'maren.exe'
if (Test-Path $maren) {
    $aside = "$maren.old-" + (Get-Date -Format 'yyyyMMdd-HHmmss')
    Move-Item -Force $maren $aside
    Remove-Item -Force $aside -ErrorAction SilentlyContinue  # stays if it still runs
}
Copy-Item $got $maren
Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', "$userPath;$dir", 'User')
    Write-Host "added $dir to your PATH (open a new terminal)"
}
Write-Host "installed maren $tag to $dir"
