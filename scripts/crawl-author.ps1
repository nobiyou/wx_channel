<#
.SYNOPSIS
    微信视频号 - 作者主页数据爬取与导出 PowerShell 脚本
.DESCRIPTION
    支持通过作者昵称搜索或直接提供 username，自动化分页爬取作者主页全部视频、
    互动数据（点赞/评论/收藏/转发）、视频下载直链与解密 Key、BGM、公众号图文文章及话题标签。
    结果自动导出为结构化 JSON 与 Excel 兼容的 UTF-8 BOM CSV 文件。
.EXAMPLE
    .\scripts\crawl-author.ps1 -Keyword "房主任"
    .\scripts\crawl-author.ps1 -Username "v2_060000231003b119ec83..." -MaxPages 5
#>

param(
    [string]$Keyword = "",
    [string]$Username = "",
    [int]$Port = 2026,
    [int]$MaxPages = 0,
    [string]$OutputDir = "downloads",
    [ValidateSet("all", "json", "csv")]
    [string]$Format = "all"
)

$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$baseUrl = "http://127.0.0.1:$Port"

if (-not $Keyword -and -not $Username) {
    Write-Host "[-] 错误: 请至少提供 -Keyword 或 -Username 其中之一。" -ForegroundColor Red
    Write-Host "    例如: .\scripts\crawl-author.ps1 -Keyword `"房主任`""
    Write-Host "    例如: .\scripts\crawl-author.ps1 -Username `"v2_060000231003b119ec83...`""
    exit 1
}

# 1. 检查本地服务状态
try {
    $status = Invoke-RestMethod -Uri "$baseUrl/api/channels/status" -Method Get -TimeoutSec 5
    $readyClients = @($status.clients | Where-Object { $_.api_ready -eq $true })
    Write-Host "[*] wx_channel 服务正常运行 | 在线客户端: $($status.clients.Count) (API 就绪: $($readyClients.Count))" -ForegroundColor Green
    if ($readyClients.Count -eq 0) {
        Write-Host "[!] 警告: 当前没有 API 就绪的微信视频号客户端，请在微信中打开视频号。" -ForegroundColor Yellow
    }
} catch {
    Write-Host "[!] 无法连接到本地 wx_channel 服务: $_" -ForegroundColor Red
    Write-Host "    请确认 wx_channel.exe 是否已在运行，且 API 端口为 $Port"
    exit 1
}

# 2. 搜索或指定作者
$authorInfo = @{
    nickname = "author"
    username = $Username
}

if (-not $Username) {
    Write-Host "[*] 正在搜索作者: $Keyword ..." -ForegroundColor Cyan
    $searchUrl = "$baseUrl/api/channels/contact/search?keyword=$([Uri]::EscapeDataString($Keyword))"
    $searchResp = Invoke-RestMethod -Uri $searchUrl -Method Get -TimeoutSec 30
    
    $infoList = $searchResp.data.infoList
    if (-not $infoList -or $infoList.Count -eq 0) {
        Write-Host "[-] 未找到与 '$Keyword' 相关的作者账号，请更换关键词重试。" -ForegroundColor Red
        exit 1
    }

    Write-Host "[+] 找到 $($infoList.Count) 个相关作者账号:" -ForegroundColor Green
    $firstMatch = $null
    for ($i = 0; $i -lt $infoList.Count; $i++) {
        $c = if ($infoList[$i].contact) { $infoList[$i].contact } else { $infoList[$i] }
        $auth = if ($c.authProfession) { $c.authProfession } else { "无" }
        Write-Host "    [$($i+1)] $($c.nickname) (ID: $($c.username.Substring(0, [Math]::Min(16, $c.username.Length)))...) | 认证: $auth"
        if ($i -eq 0) {
            $firstMatch = $c
        }
    }

    $Username = $firstMatch.username
    $authorInfo.nickname = $firstMatch.nickname
    $authorInfo.username = $firstMatch.username
    $authorInfo.avatar = $firstMatch.headUrl
    $authorInfo.signature = $firstMatch.signature
    $authorInfo.auth_info = $firstMatch.authProfession
    Write-Host "[*] 默认选择首选账号: $($authorInfo.nickname) ($Username)" -ForegroundColor Cyan
}

# 3. 循环分页爬取
$allVideos = [System.Collections.Generic.List[PSCustomObject]]::new()
$seenIds = [System.Collections.Generic.HashSet[string]]::new()
$nextMarker = ""
$page = 1

Write-Host "[*] 开始爬取作者视频列表 (username: $Username) ..." -ForegroundColor Cyan

while ($true) {
    $feedUrl = "$baseUrl/api/channels/contact/feed/list?username=$([Uri]::EscapeDataString($Username))"
    if ($nextMarker) {
        $feedUrl += "&next_marker=$([Uri]::EscapeDataString($nextMarker))"
    }

    Write-Host "    [-] 正在获取第 $page 页数据 ..." -ForegroundColor Gray
    try {
        $feedResp = Invoke-RestMethod -Uri $feedUrl -Method Get -TimeoutSec 60
    } catch {
        Write-Host "[!] 第 $page 页获取失败: $_" -ForegroundColor Red
        break
    }

    $items = if ($feedResp.data.object) { $feedResp.data.object } else { $feedResp.data.objectList }
    if (-not $items -and ($feedResp.data -is [System.Collections.IEnumerable])) {
        $items = $feedResp.data
    }

    $pageCount = 0
    foreach ($item in $items) {
        $vid = [string]$item.id
        if (-not $vid) { $vid = [string]$item.objectId }
        if (-not $vid -or $seenIds.Contains($vid)) { continue }
        $null = $seenIds.Add($vid)

        $desc = $item.objectDesc
        $mediaList = $desc.media
        $media = if ($mediaList -and $mediaList.Count -gt 0) { $mediaList[0] } else { @{} }

        $vUrl = [string]$media.url
        $vToken = [string]$media.urlToken
        if ($vUrl -and $vToken) {
            $sep = if ($vUrl.Contains("?")) { "&" } else { "?" }
            $vUrl = "$vUrl$sep" + "token=$vToken"
        }

        $durSec = if ($media.videoPlayLen) { [double]$media.videoPlayLen } else { 0 }
        $res = if ($media.width -and $media.height) { "$($media.width)x$($media.height)" } else { [string]$media.videoResolution }

        $pubTime = ""
        $cTime = if ($item.createtime) { $item.createtime } else { $item.createTime }
        if ($cTime) {
            $pubTime = [DateTimeOffset]::FromUnixTimeSeconds([long]$cTime).LocalDateTime.ToString("yyyy-MM-dd HH:mm:ss")
        }

        # Topics
        $topics = [System.Collections.Generic.List[string]]::new()
        if ($desc.topic) {
            foreach ($t in $desc.topic) {
                $tname = if ($t.topic) { $t.topic } elseif ($t.name) { $t.name } else { [string]$t }
                if ($tname) { $topics.Add($tname) }
            }
        }

        $videoObj = [PSCustomObject]@{
            id = $vid
            nonce_id = [string](if ($item.objectNonceId) { $item.objectNonceId } else { $item.nonceId })
            title = [string]$desc.description
            author = [string](if ($item.contact.nickname) { $item.contact.nickname } else { $item.nickname })
            author_id = [string](if ($item.contact.username) { $item.contact.username } else { $item.username })
            publish_time = $pubTime
            duration_seconds = $durSec
            resolution = $res
            like_count = [long](if ($item.likeCount) { $item.likeCount } else { 0 })
            comment_count = [long](if ($item.commentCount) { $item.commentCount } else { 0 })
            fav_count = [long](if ($item.favCount) { $item.favCount } else { 0 })
            forward_count = [long](if ($item.forwardCount) { $item.forwardCount } else { 0 })
            music_name = [string]$desc.audioInfo.songName
            music_singer = [string]$desc.audioInfo.author
            topics = [string]($topics -join ", ")
            ext_reading_title = [string]$desc.extReading.title
            video_url = $vUrl
            decrypt_key = [string]$media.decodeKey
            cover_url = [string]$media.thumbUrl
        }

        $allVideos.Add($videoObj)
        $pageCount++
    }

    Write-Host "    [+] 第 $page 页解析成功: 新增 $pageCount 条视频 (累计: $($allVideos.Count) 条)" -ForegroundColor Green

    $nextMarker = if ($feedResp.data.lastBuffer) { $feedResp.data.lastBuffer } else { $feedResp.data.lastBuff }
    $contFlag = $feedResp.data.continueFlag

    if (-not $items -or -not $nextMarker -or $contFlag -eq 0 -or $contFlag -eq $false) {
        Write-Host "[*] 已到达最后一页，爬取完成。" -ForegroundColor Cyan
        break
    }

    if ($MaxPages -gt 0 -and $page -ge $MaxPages) {
        Write-Host "[*] 已达到最大页数限制 ($MaxPages 页)，停止爬取。" -ForegroundColor Cyan
        break
    }

    $page++
    Start-Sleep -Milliseconds 800
}

if ($allVideos.Count -eq 0) {
    Write-Host "[!] 未获取到任何视频数据。" -ForegroundColor Yellow
    exit 0
}

# 4. 导出结果
$outPath = [System.IO.Path]::GetFullPath($OutputDir)
if (-not (Test-Path $outPath)) {
    $null = New-Item -ItemType Directory -Path $outPath -Force
}

$cleanNick = ($authorInfo.nickname -replace '[^a-zA-Z0-9_\-\u4e00-\u9fa5]', '')
if (-not $cleanNick) { $cleanNick = "author" }
$safeUid = $Username.Substring(0, [Math]::Min(12, $Username.Length))
$baseName = "${cleanNick}_${safeUid}"

if ($Format -in @("all", "json")) {
    $jsonFile = Join-Path $outPath "${baseName}_profile.json"
    $exportObj = [PSCustomObject]@{
        crawl_time = (Get-Date).ToString("yyyy-MM-dd HH:mm:ss")
        author = $authorInfo
        video_count = $allVideos.Count
        videos = $allVideos
    }
    $exportObj | ConvertTo-Json -Depth 6 | Out-File -FilePath $jsonFile -Encoding utf8
    Write-Host "[✓] JSON 数据已导出: $jsonFile" -ForegroundColor Green
}

if ($Format -in @("all", "csv")) {
    $csvFile = Join-Path $outPath "${baseName}_videos.csv"
    $csvHeaders = @("视频ID","NonceID","视频标题","作者昵称","作者ID","发布时间","时长(秒)","分辨率","点赞数","评论数","收藏数","转发数","BGM歌名","BGM歌手","话题标签","公众号图文标题","视频直链","解密Key","封面链接")
    
    $sb = [System.Text.StringBuilder]::new()
    $null = $sb.AppendLine(($csvHeaders -join ","))

    foreach ($v in $allVideos) {
        $fields = @(
            $v.id,
            $v.nonce_id,
            ('"' + ($v.title -replace '"', '""') + '"'),
            ('"' + ($v.author -replace '"', '""') + '"'),
            $v.author_id,
            $v.publish_time,
            $v.duration_seconds,
            $v.resolution,
            $v.like_count,
            $v.comment_count,
            $v.fav_count,
            $v.forward_count,
            ('"' + ($v.music_name -replace '"', '""') + '"'),
            ('"' + ($v.music_singer -replace '"', '""') + '"'),
            ('"' + ($v.topics -replace '"', '""') + '"'),
            ('"' + ($v.ext_reading_title -replace '"', '""') + '"'),
            ('"' + ($v.video_url -replace '"', '""') + '"'),
            $v.decrypt_key,
            ('"' + ($v.cover_url -replace '"', '""') + '"')
        )
        $null = $sb.AppendLine(($fields -join ","))
    }

    # 写入 UTF-8 BOM
    $utf8Bom = [System.Text.UTF8Encoding]::new($true)
    [System.IO.File]::WriteAllText($csvFile, $sb.ToString(), $utf8Bom)
    Write-Host "[✓] CSV 表格已导出: $csvFile" -ForegroundColor Green
}

Write-Host "`n========================================================" -ForegroundColor Yellow
Write-Host "📊 爬取完成统计:" -ForegroundColor Yellow
Write-Host "   作者: $($authorInfo.nickname) (ID: $Username)"
Write-Host "   视频总数: $($allVideos.Count) 个"
$totLikes = ($allVideos | Measure-Object -Property like_count -Sum).Sum
$totComments = ($allVideos | Measure-Object -Property comment_count -Sum).Sum
$totForwards = ($allVideos | Measure-Object -Property forward_count -Sum).Sum
Write-Host "   累计获赞: {0:N0} | 累计评论: {1:N0} | 累计转发: {2:N0}" -f $totLikes, $totComments, $totForwards
Write-Host "========================================================" -ForegroundColor Yellow
