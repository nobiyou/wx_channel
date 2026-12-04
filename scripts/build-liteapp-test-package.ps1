param([string]$OutputDir = '', [string]$NativeDLL = '')
$ErrorActionPreference = 'Stop'
$repoRoot = Split-Path -Parent $PSScriptRoot
$version = '5.7.21'
$versionFile = Join-Path $repoRoot 'internal\version\version.go'
if (Test-Path $versionFile) {
    $match = [regex]::Match([System.IO.File]::ReadAllText($versionFile), 'const Current = "([^"]+)"')
    if ($match.Success) { $version = $match.Groups[1].Value }
}
$today = Get-Date -Format 'yyyyMMdd'
if (-not $OutputDir) { $OutputDir = Join-Path $repoRoot ("release\v{0}-liteapp-embedded-menu-test-{1}" -f $version, $today) }
$OutputDir = [IO.Path]::GetFullPath($OutputDir)
$name = ("wx_channel_v{0}_liteapp_embedded_menu_test_{1}_win64" -f $version, $today)
$package = Join-Path $OutputDir $name
if (Test-Path -LiteralPath $package) { Remove-Item -LiteralPath $package -Recurse -Force }
$utf8 = [Text.UTF8Encoding]::new($false)
if (-not $NativeDLL) {
    & (Join-Path $PSScriptRoot 'build-liteapp-native.ps1') -OutputDir (Join-Path $repoRoot '.codex-cache\native-dll-build') -Test
    & (Join-Path $PSScriptRoot 'build-liteapp-native.ps1') -OutputDir (Join-Path $repoRoot '.codex-cache\native-dll-build')
    $NativeDLL = Join-Path $repoRoot '.codex-cache\native-dll-build\wx_channel_liteapp.dll'
}
if (-not [IO.Path]::IsPathRooted($NativeDLL) -or -not (Test-Path -LiteralPath $NativeDLL -PathType Leaf)) { throw 'NativeDLL must point to an already verified absolute DLL path' }
New-Item -ItemType Directory -Path (Join-Path $package 'licenses') -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $repoRoot 'native\third_party\minhook\LICENSE.txt') -Destination (Join-Path $package 'licenses\MinHook.txt')
$embeddedDir = [IO.Path]::GetFullPath((Join-Path $repoRoot 'internal\liteapp\runtime'))
$embeddedDLL = Join-Path $embeddedDir 'wx_channel_liteapp.dll'
$hadEmbeddedDir = Test-Path -LiteralPath $embeddedDir -PathType Container
$previousPayload = $null
if (Test-Path -LiteralPath $embeddedDLL) { $previousPayload = [IO.File]::ReadAllBytes($embeddedDLL) }
$nativeHash = (Get-FileHash -LiteralPath $NativeDLL -Algorithm SHA256).Hash.ToLowerInvariant()
Push-Location $repoRoot
try {
    New-Item -ItemType Directory -Path $embeddedDir -Force | Out-Null
    [IO.File]::WriteAllBytes($embeddedDLL, [IO.File]::ReadAllBytes($NativeDLL))
    # Keep Go/cgo's compiler unchanged; only the injected DLL requires MSVC.
    & go build -mod=vendor '-tags=zombiezen_sqlite,liteapp_embedded' "-ldflags=-s -w -extldflags '-static'" -o (Join-Path $package 'wx_channel_liteapp_test.exe') .
    if ($LASTEXITCODE -ne 0) { throw 'Native test assistant build failed' }
    $commit = & git rev-parse HEAD
} finally {
    try {
        if ($null -ne $previousPayload) {
            [IO.File]::WriteAllBytes($embeddedDLL, [byte[]]$previousPayload)
        } elseif (Test-Path -LiteralPath $embeddedDLL) {
            Remove-Item -LiteralPath $embeddedDLL -Force
        }
        if (-not $hadEmbeddedDir -and (Test-Path -LiteralPath $embeddedDir) -and
            -not (Get-ChildItem -LiteralPath $embeddedDir -Force | Select-Object -First 1)) {
            # No recursive removal: never delete another build's files.
            Remove-Item -LiteralPath $embeddedDir -ErrorAction Stop
        }
    } finally { Pop-Location }
}
Copy-Item -LiteralPath (Join-Path $repoRoot 'web') -Destination $package -Recurse
$config = @'
port: 2125
default_port: 2125
download_dir: downloads
download_filename_template: ""
log_file: logs/wx_channel-liteapp-native-test.log
cloud_enabled: false
radar_enabled: false
mcp_enabled: true
auto_open_channels: false
# 空值/off=保持现状；web=备份后启用网页兼容；status/restore=检查/恢复后退出
# 首次切换需先完全退出微信，并以管理员权限运行助手
finder_mode: ""
# 留空自动查找；也可指定 engineConfig.json 的完整路径
finder_config: ""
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
$metadata = [ordered]@{
    name = $name; source_commit = $commit.Trim(); source_dirty = $true
    platform = 'windows/amd64'; transport = 'native-dll'; compiler = 'MSVC /MT'
    dll_embedded = $true; embedded_dll_sha256 = $nativeHash
    python_required = $false; frida_required = $false
    entrypoint = 'wx_channel_liteapp_test.exe'; config = 'config.yaml'
    supported_flue_sha256 = '852ace3fc1d2d865ac99f3b87bf83c28595a5076577ce498801a9eab2b74fe48'
}
[IO.File]::WriteAllText((Join-Path $package 'build-info.json'), ($metadata | ConvertTo-Json) + "`r`n", $utf8)
$checksums = Get-ChildItem -LiteralPath $package -Recurse -File | Sort-Object FullName | ForEach-Object {
    $relative = $_.FullName.Substring($package.Length).TrimStart('\', '/').Replace('\', '/')
    (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + $relative
}
[IO.File]::WriteAllLines((Join-Path $package 'SHA256SUMS.txt'), $checksums, $utf8)
$archive = Join-Path $OutputDir ($name + '.zip')
Compress-Archive -LiteralPath $package -DestinationPath $archive -CompressionLevel Optimal
Get-Item -LiteralPath $archive | Select-Object FullName,Length
