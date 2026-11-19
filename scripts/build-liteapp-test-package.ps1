param([string]$OutputDir = '', [string]$NativeDLL = '')
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
if (-not $OutputDir) { $OutputDir = Join-Path $repoRoot 'release\v5.7.20-liteapp-native-test-20261119' }
$OutputDir = [IO.Path]::GetFullPath($OutputDir)
$name = 'wx_channel_v5.7.20_liteapp_native_test_20261119_win64'
$package = Join-Path $OutputDir $name
if (Test-Path -LiteralPath $package) { throw 'Package directory already exists; choose a new output directory' }
New-Item -ItemType Directory -Path (Join-Path $package 'runtime'),(Join-Path $package 'licenses') -Force | Out-Null
$utf8 = [Text.UTF8Encoding]::new($false)
if (-not $NativeDLL) {
    & (Join-Path $PSScriptRoot 'build-liteapp-native.ps1') -OutputDir (Join-Path $repoRoot '.codex-cache\native-dll-build') -Test
    & (Join-Path $PSScriptRoot 'build-liteapp-native.ps1') -OutputDir (Join-Path $repoRoot '.codex-cache\native-dll-build')
    $NativeDLL = Join-Path $repoRoot '.codex-cache\native-dll-build\wx_channel_liteapp.dll'
}
if (-not [IO.Path]::IsPathRooted($NativeDLL) -or -not (Test-Path -LiteralPath $NativeDLL -PathType Leaf)) { throw 'NativeDLL must point to an already verified absolute DLL path' }
Copy-Item -LiteralPath $NativeDLL -Destination (Join-Path $package 'runtime\wx_channel_liteapp.dll')
Copy-Item -LiteralPath (Join-Path $repoRoot 'native\third_party\minhook\LICENSE.txt') -Destination (Join-Path $package 'licenses\MinHook.txt')
Push-Location $repoRoot
try {
    # Keep Go/cgo's compiler unchanged; only the injected DLL requires MSVC.
    & go build -mod=vendor -tags=zombiezen_sqlite "-ldflags=-s -w -extldflags '-static'" -o (Join-Path $package 'wx_channel_liteapp_test.exe') .
    if ($LASTEXITCODE -ne 0) { throw 'Native test assistant build failed' }
    $commit = & git rev-parse HEAD
} finally { Pop-Location }
Copy-Item -LiteralPath (Join-Path $repoRoot 'web') -Destination $package -Recurse
$config = @'
port: 2125
default_port: 2125
download_dir: downloads
log_file: logs/wx_channel-liteapp-native-test.log
cloud_enabled: false
radar_enabled: false
mcp_enabled: true
auto_open_channels: false
save_page_snapshot: false
save_page_js: false
allowed_origins:
  - 'http://127.0.0.1:2125'
  - 'http://localhost:2125'
  - 'http://127.0.0.1:2126'
  - 'http://localhost:2126'
  - 'https://channels.weixin.qq.com'
  - 'https://mp.weixin.qq.com'
'@
[IO.File]::WriteAllText((Join-Path $package 'config.yaml'), $config + "`r`n", $utf8)
$launcher = @'
@echo off
setlocal
cd /d "%~dp0"
"%~dp0wx_channel_liteapp_test.exe" --config "%~dp0config.yaml" --liteapp-dll "%~dp0runtime\wx_channel_liteapp.dll" %*
set "test_result=%errorlevel%"
if not "%test_result%"=="0" pause
exit /b %test_result%
'@
[IO.File]::WriteAllText((Join-Path $package 'start-test.cmd'), ($launcher -replace "`r?`n","`r`n") + "`r`n", [Text.Encoding]::ASCII)
$metadata = [ordered]@{
    name = $name; source_commit = $commit.Trim(); source_dirty = $true
    platform = 'windows/amd64'; transport = 'native-dll'; compiler = 'MSVC /MT'
    python_required = $false; frida_required = $false
    entrypoint = 'start-test.cmd'; config = 'config.yaml'
    supported_flue_sha256 = '852ace3fc1d2d865ac99f3b87bf83c28595a5076577ce498801a9eab2b74fe48'
}
[IO.File]::WriteAllText((Join-Path $package 'build-info.json'), ($metadata | ConvertTo-Json) + "`r`n", $utf8)
$checksums = Get-ChildItem -LiteralPath $package -Recurse -File | Sort-Object FullName | ForEach-Object {
    $relative = [IO.Path]::GetRelativePath($package, $_.FullName).Replace('\','/')
    (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + $relative
}
[IO.File]::WriteAllLines((Join-Path $package 'SHA256SUMS.txt'), $checksums, $utf8)
$archive = Join-Path $OutputDir ($name + '.zip')
Compress-Archive -LiteralPath $package -DestinationPath $archive -CompressionLevel Optimal
Get-Item -LiteralPath $archive | Select-Object FullName,Length
