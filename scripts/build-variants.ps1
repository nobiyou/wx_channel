param(
    [string]$PackageReleaseDir = '',
    [switch]$IncludeVideoAnalysisPackage
)

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$configPath = Join-Path $repoRoot 'internal\config\config.go'
$versionPath = Join-Path $repoRoot 'internal\version\version.go'
$utf8NoBom = [System.Text.UTF8Encoding]::new($false)
$originalConfigBytes = [System.IO.File]::ReadAllBytes($configPath)
$originalConfig = $utf8NoBom.GetString($originalConfigBytes)

$patterns = @{
    'cloud_enabled' = 'viper\.SetDefault\("cloud_enabled",\s*(true|false)\)'
    'radar_enabled' = 'viper\.SetDefault\("radar_enabled",\s*(true|false)\)'
    'auto_open_channels' = 'viper\.SetDefault\("auto_open_channels",\s*(true|false)\)'
}

function Write-Utf8File {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Path,
        [Parameter(Mandatory = $true)]
        [string]$Content
    )

    [System.IO.File]::WriteAllText($Path, $Content, $utf8NoBom)
}

function Read-Utf8File {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Path
    )

    return $utf8NoBom.GetString([System.IO.File]::ReadAllBytes($Path))
}

function Assert-LastExitCode {
    param(
        [Parameter(Mandatory = $true)]
        [string]$CommandName
    )

    if ($LASTEXITCODE -ne 0) {
        throw "$CommandName failed with exit code $LASTEXITCODE."
    }
}

function Get-AppVersion {
    $content = Read-Utf8File -Path $versionPath
    $match = [System.Text.RegularExpressions.Regex]::Match($content, 'const Current = "([^"]+)"')
    if (-not $match.Success) {
        throw 'Could not read version from internal/version/version.go.'
    }
    return $match.Groups[1].Value
}

function Set-ConfigDefault {
    param(
        [Parameter(Mandatory = $true)]
        [string]$Key,
        [Parameter(Mandatory = $true)]
        [bool]$Enabled
    )

    if ($Key -notin @('cloud_enabled', 'radar_enabled', 'auto_open_channels')) {
        throw "Unsupported config key: $Key"
    }

    $replacement = if ($Enabled) {
        "viper.SetDefault(""$Key"", true)"
    } else {
        "viper.SetDefault(""$Key"", false)"
    }

    $current = Read-Utf8File -Path $configPath
    $match = [System.Text.RegularExpressions.Regex]::Match($current, $patterns[$Key])
    if (-not $match.Success) {
        throw "Could not locate default config for $Key."
    }

    $updated = $current.Remove($match.Index, $match.Length).Insert($match.Index, $replacement)
    Write-Utf8File -Path $configPath -Content $updated
}

function Set-VariantDefaults {
    param(
        [Parameter(Mandatory = $true)]
        [bool]$CloudEnabled,
        [Parameter(Mandatory = $true)]
        [bool]$RadarEnabled,
        [Parameter(Mandatory = $true)]
        [bool]$AutoOpenChannels
    )

    Set-ConfigDefault -Key 'cloud_enabled' -Enabled $CloudEnabled
    Set-ConfigDefault -Key 'radar_enabled' -Enabled $RadarEnabled
    Set-ConfigDefault -Key 'auto_open_channels' -Enabled $AutoOpenChannels
}

function Invoke-GoWinres {
    $resourcePaths = @(
        (Join-Path $repoRoot 'rsrc_windows_386.syso'),
        (Join-Path $repoRoot 'rsrc_windows_amd64.syso')
    )
    $missingResources = @($resourcePaths | Where-Object { -not (Test-Path $_) })
    if ($missingResources.Count -eq 0) {
        Write-Host '==> Reuse existing Windows resources' -ForegroundColor DarkGray
        return
    }

    $command = Get-Command go-winres -ErrorAction SilentlyContinue
    if ($null -ne $command) {
        & $command.Source make
        Assert-LastExitCode -CommandName 'go-winres make'
        return
    }

    go run -mod=mod github.com/tc-hib/go-winres@latest make
    Assert-LastExitCode -CommandName 'go run github.com/tc-hib/go-winres@latest make'
}

function Ensure-LiteAppNativeDLL {
    $nativeDllPath = Join-Path $repoRoot '.codex-cache\native-dll-build\wx_channel_liteapp.dll'
    if (-not (Test-Path -LiteralPath $nativeDllPath -PathType Leaf)) {
        Write-Host '==> Build native LiteApp DLL' -ForegroundColor Cyan
        & (Join-Path $PSScriptRoot 'build-liteapp-native.ps1') -OutputDir (Join-Path $repoRoot '.codex-cache\native-dll-build')
        Assert-LastExitCode -CommandName 'build-liteapp-native.ps1'
    }
    $embeddedDir = Join-Path $repoRoot 'internal\liteapp\runtime'
    if (-not (Test-Path $embeddedDir)) {
        New-Item -ItemType Directory -Path $embeddedDir -Force | Out-Null
    }
    $embeddedDll = Join-Path $embeddedDir 'wx_channel_liteapp.dll'
    if (-not (Test-Path -LiteralPath $embeddedDll -PathType Leaf) -or 
        ((Get-Item -LiteralPath $embeddedDll).Length -ne (Get-Item -LiteralPath $nativeDllPath).Length)) {
        Copy-Item -LiteralPath $nativeDllPath -Destination $embeddedDll -Force
    }
}

function Invoke-GoBuild {
    param(
        [Parameter(Mandatory = $true)]
        [string]$OutputName
    )

    Ensure-LiteAppNativeDLL

    Push-Location $repoRoot
    try {
        $env:GOOS = ''
        $env:GOARCH = ''
        $env:CGO_ENABLED = '1'
        $ldflags = "-w -s -extldflags '-static'"
        if (Test-Path $OutputName) {
            Remove-Item $OutputName -Force
        }
        go build -mod=vendor '-tags=zombiezen_sqlite,liteapp_embedded' "-ldflags=$ldflags" -o $OutputName
        Assert-LastExitCode -CommandName ("go build -o " + $OutputName)
    }
    finally {
        Pop-Location
    }
}

function New-ZipPackage {
    param(
        [Parameter(Mandatory = $true)]
        [string]$ReleaseExe,
        [Parameter(Mandatory = $true)]
        [string]$PackageExeName,
        [Parameter(Mandatory = $true)]
        [string]$ZipPath,
        [bool]$IncludeFFmpeg = $false
    )

    $tempDir = Join-Path ([System.IO.Path]::GetTempPath()) ("wx_channel_pkg_" + [System.Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force -Path $tempDir | Out-Null

    try {
        Copy-Item (Join-Path $repoRoot 'README.md') $tempDir -Force
        Copy-Item (Join-Path $repoRoot 'config.yaml.example') $tempDir -Force
        Copy-Item (Join-Path $repoRoot 'config.yaml.full') $tempDir -Force
        foreach ($mcpExample in @('mcp.json.example', 'mcp.codex.toml.example', 'mcp.dsh.yaml.example')) {
            Copy-Item (Join-Path $repoRoot $mcpExample) $tempDir -Force
        }
        foreach ($skillName in @('wechat-channel-insight', 'wechat-channel-video-analysis')) {
            $skillSource = Join-Path $repoRoot ('.agents\skills\' + $skillName)
            if (Test-Path $skillSource) {
                $skillDestination = Join-Path $tempDir ('.agents\skills\' + $skillName)
                New-Item -ItemType Directory -Force -Path $skillDestination | Out-Null
                Copy-Item (Join-Path $skillSource '*') $skillDestination -Recurse -Force
            }
        }
        if ($IncludeFFmpeg) {
            $ffmpegSource = Join-Path $repoRoot 'tools\ffmpeg'
            $ffmpegExecutable = Join-Path $ffmpegSource 'bin\ffmpeg.exe'
            if (-not (Test-Path -LiteralPath $ffmpegExecutable -PathType Leaf)) {
                throw "Video analysis package requires $ffmpegExecutable. Put a Windows FFmpeg build there and retry."
            }
            $toolsDestination = Join-Path $tempDir 'tools'
            New-Item -ItemType Directory -Force -Path $toolsDestination | Out-Null
            Copy-Item -LiteralPath $ffmpegSource -Destination $toolsDestination -Recurse -Force
        }
        Copy-Item (Join-Path $repoRoot 'web') (Join-Path $tempDir 'web') -Recurse -Force
        Copy-Item $ReleaseExe (Join-Path $tempDir $PackageExeName) -Force

        if (Test-Path $ZipPath) {
            Remove-Item $ZipPath -Force
        }
        Compress-Archive -Path (Join-Path $tempDir '*') -DestinationPath $ZipPath -Force
    }
    finally {
        if (Test-Path $tempDir) {
            Remove-Item $tempDir -Recurse -Force
        }
    }
}

$version = Get-AppVersion
$releaseDir = if ([string]::IsNullOrWhiteSpace($PackageReleaseDir)) {
    Join-Path $repoRoot ("release\v{0}" -f $version)
} else {
    [System.IO.Path]::GetFullPath($PackageReleaseDir)
}
$variants = @(
    [pscustomobject]@{
        Label = 'standard'
        RootExe = 'wx_channel.exe'
        ReleaseName = "wx_channel_v$version.exe"
        ReleaseZip = "wx_channel_v$version.zip"
        CloudEnabled = $false
        RadarEnabled = $false
        AutoOpenChannels = $false
        PackageExeName = 'wx_channel.exe'
    },
    [pscustomobject]@{
        Label = 'cloud'
        RootExe = 'wx_channel_cloud.exe'
        ReleaseName = "wx_channel_cloud_v$version.exe"
        ReleaseZip = "wx_channel_cloud_v$version.zip"
        CloudEnabled = $true
        RadarEnabled = $false
        AutoOpenChannels = $true
        PackageExeName = 'wx_channel_cloud.exe'
    },
    [pscustomobject]@{
        Label = 'radar'
        RootExe = 'wx_channel_radar.exe'
        ReleaseName = "wx_channel_radar_v$version.exe"
        ReleaseZip = "wx_channel_radar_v$version.zip"
        CloudEnabled = $false
        RadarEnabled = $true
        AutoOpenChannels = $false
        PackageExeName = 'wx_channel_radar.exe'
    }
)

try {
    New-Item -ItemType Directory -Force -Path $releaseDir | Out-Null
    foreach ($staleItem in @(
        "wx_channel_v$version.exe",
        "wx_channel_v$version.zip",
        "wx_channel_cloud_v$version.exe",
        "wx_channel_cloud_v$version.zip",
        "wx_channel_radar_v$version.exe",
        "wx_channel_radar_v$version.zip",
        "wx_channel_video_analysis_v$version.zip"
    )) {
        $stalePath = Join-Path $releaseDir $staleItem
        if (Test-Path $stalePath) {
            try {
                Remove-Item $stalePath -Force -ErrorAction Stop
            } catch {
                $backupOld = "$stalePath.old_$([guid]::NewGuid().ToString('n').Substring(0,8))"
                Move-Item $stalePath $backupOld -Force -ErrorAction SilentlyContinue
            }
        }
    }

    Push-Location $repoRoot
    try {
        Write-Host '==> Generate Windows resources' -ForegroundColor Cyan
        Invoke-GoWinres
    }
    finally {
        Pop-Location
    }

    foreach ($variant in $variants) {
        Write-Host ("==> Build {0} (cloud_enabled={1}, radar_enabled={2}, auto_open_channels={3})" -f $variant.Label, $variant.CloudEnabled.ToString().ToLowerInvariant(), $variant.RadarEnabled.ToString().ToLowerInvariant(), $variant.AutoOpenChannels.ToString().ToLowerInvariant()) -ForegroundColor Cyan

        Set-VariantDefaults -CloudEnabled $variant.CloudEnabled -RadarEnabled $variant.RadarEnabled -AutoOpenChannels $variant.AutoOpenChannels
        Invoke-GoBuild -OutputName $variant.RootExe

        $releaseExe = Join-Path $releaseDir $variant.ReleaseName
        $releaseZip = Join-Path $releaseDir $variant.ReleaseZip

        Copy-Item (Join-Path $repoRoot $variant.RootExe) $releaseExe -Force
        New-ZipPackage -ReleaseExe $releaseExe -PackageExeName $variant.PackageExeName -ZipPath $releaseZip -IncludeFFmpeg:$false

        if ($IncludeVideoAnalysisPackage -and $variant.Label -eq 'standard') {
            $videoAnalysisZip = Join-Path $releaseDir "wx_channel_video_analysis_v$version.zip"
            New-ZipPackage -ReleaseExe $releaseExe -PackageExeName $variant.PackageExeName -ZipPath $videoAnalysisZip -IncludeFFmpeg:$true
        }
    }

    $checksumFiles = @(
        "wx_channel_cloud_v$version.exe",
        "wx_channel_cloud_v$version.zip",
        "wx_channel_radar_v$version.exe",
        "wx_channel_radar_v$version.zip",
        "wx_channel_v$version.exe",
        "wx_channel_v$version.zip"
    )
    $lines = @()
    foreach ($item in $checksumFiles) {
        $filePath = Join-Path $releaseDir $item
        if (Test-Path $filePath) {
            $hash = (Get-FileHash -Path $filePath -Algorithm SHA256).Hash.ToLowerInvariant()
            $lines += "$hash  $item"
        }
    }
    if ($lines.Count -gt 0) {
        [System.IO.File]::WriteAllLines((Join-Path $releaseDir 'SHA256SUMS.txt'), $lines, $utf8NoBom)
        Write-Host '==> Updated SHA256SUMS.txt' -ForegroundColor Green
    }
}
finally {
    [System.IO.File]::WriteAllBytes($configPath, $originalConfigBytes)
    Write-Host '==> Restored internal/config/config.go' -ForegroundColor DarkGray
}

Get-ChildItem $releaseDir | Select-Object Name, Length, LastWriteTime | Format-Table -AutoSize
Write-Host '==> Variant build complete' -ForegroundColor Green
