#!/usr/bin/env pwsh
# YTGo Build Script
# Usage: ./build.ps1 [-NoLibMpv] [-Version "1.0.0"] [-OutputDir "dist"]

param(
    [switch]$NoLibMpv,
    [string]$Version = "0.1.0",
    [string]$OutputDir = "dist",
    # Official (release) builds run in the GUI subsystem: no debug console
    # window. Use -Debug to keep a console for log inspection during dev.
    [switch]$Debug,
    [switch]$Installer
)

$ErrorActionPreference = "Stop"

Write-Host "=== YTGo Build Script ===" -ForegroundColor Cyan
Write-Host "Version: $Version" -ForegroundColor Gray
Write-Host "Output:  $OutputDir" -ForegroundColor Gray
$libMpvLabel = if ($NoLibMpv) { 'Disabled' } else { 'Enabled' }
$subsystemLabel = if ($Debug) { 'console (debug)' } else { 'windowsgui (no console)' }
Write-Host "LibMPV:  $libMpvLabel" -ForegroundColor Gray
Write-Host "Subsystem: $subsystemLabel" -ForegroundColor Gray

# Clean output
if (Test-Path $OutputDir) {
    Remove-Item -Recurse -Force $OutputDir
}
New-Item -ItemType Directory -Force -Path $OutputDir | Out-Null

# Build tags
$tags = @()
if ($NoLibMpv) { $tags += "nompv" } else { $tags += "libmpv" }
$tagStr = $tags -join " "

Write-Host "`nBuilding with tags: $tagStr" -ForegroundColor Yellow

# Embed the Windows icon: compile icon.rc -> rsrc.syso with windres, then
# build the package (the .syso in the dir is linked automatically) so
# ytgo.exe carries its icon in Explorer.
if (Test-Path ".\icon.rc") {
    Write-Host "Compiling icon.rc -> rsrc.syso..." -ForegroundColor Gray
    windres -O coff icon.rc -o rsrc.syso
    if (-not (Test-Path ".\rsrc.syso")) {
        Write-Warning "windres failed — exe will ship without the custom icon"
    }
}

# Build. -H windowsgui hides the console window for official builds; the
# dev/debug build keeps it so log output is visible.
$ldflags = "-s -w -X main.buildID=$Version"
if (-not $Debug) {
    $ldflags = "-H windowsgui " + $ldflags
}
$goCmd = "go build -tags `"$tagStr`" -ldflags `"$ldflags`" -o $OutputDir\ytgo.exe ."
Write-Host "Running: $goCmd" -ForegroundColor Gray
Invoke-Expression $goCmd

if (-not (Test-Path "$OutputDir\ytgo.exe")) {
    Write-Error "Build failed: ytgo.exe not found"
    exit 1
}

Write-Host "`nBuild successful!" -ForegroundColor Green

# Copy assets
$assets = @(
    "ui\index.html",
    "ui\app.js",
    "ui\native.html",
    "ui\native.js",
    "ui\icon.png",
    "ui\vendor\qrcode.min.js",
    "internal\i18n\zh-TW.json",
    "internal\i18n\zh-CN.json",
    "internal\i18n\en.json"
)

Write-Host "Copying assets..." -ForegroundColor Yellow
foreach ($asset in $assets) {
    $dest = "$OutputDir\$asset"
    $dir = Split-Path $dest -Parent
    if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    Copy-Item -Force $asset $dest
    Write-Host "  $asset" -ForegroundColor Gray
}

# Copy libmpv-2.dll if exists (for libmpv build). Prefer the full ~98 MB
# YTDual build (complete codec set) over the slim C:\mpv shared library.
if (-not $NoLibMpv) {
    $libmpvPaths = @(
        "C:\Program Files\YTDual\lib\libmpv-2.dll",
        "C:\mpv\lib\libmpv-2.dll",
        "C:\mpv\bin\libmpv-2.dll",
        ".\libmpv-2.dll",
        "..\..\libmpv-2.dll"
    )
    foreach ($p in $libmpvPaths) {
        if (Test-Path $p) {
            Copy-Item -Force $p "$OutputDir\libmpv-2.dll"
            Write-Host "Copied libmpv-2.dll from $p" -ForegroundColor Green
            break
        }
    }
}

# Create portable zip
Write-Host "`nCreating portable zip..." -ForegroundColor Yellow
$zipName = "YTGo_${Version}_portable.zip"
if (Get-Command "Compress-Archive" -ErrorAction SilentlyContinue) {
    Compress-Archive -Path "$OutputDir\*" -DestinationPath "$OutputDir\$zipName" -Force
    Write-Host "Created $OutputDir\$zipName" -ForegroundColor Green
}

Write-Host "`n=== Build Complete ===" -ForegroundColor Cyan
Write-Host "Executable: $OutputDir\ytgo.exe" -ForegroundColor Gray
if (Test-Path "$OutputDir\libmpv-2.dll") {
    Write-Host "libmpv-2.dll: Included" -ForegroundColor Gray
}
Write-Host "Assets:     Copied to $OutputDir\" -ForegroundColor Gray