<#
.SYNOPSIS
    微信视频号 - 直播数据获取工具 (直播历史/回放下载/实时互动与弹幕监听)
.DESCRIPTION
    支持3种工作模式:
    1. replay / history: 抓取博主历史直播场次与回放列表，导出 Excel 友好 CSV (带 UTF-8 BOM) 与 JSON，可选 -Download 自动下载回放。
    2. monitor / interaction: 实时监听正在进行的直播间在线人数、点赞、弹幕、进房、打赏礼物与带货橱窗商品，导出复盘报告与弹幕明细。
    3. record: 快速启动当前正在直播的视频流录制任务。
.EXAMPLE
    .\scripts\crawl-live.ps1 -Author "博主名称"
    .\scripts\crawl-live.ps1 -Username "v2_060000...@" -Download
    .\scripts\crawl-live.ps1 -Mode monitor -Duration 60
    .\scripts\crawl-live.ps1 -Mode record
#>

param(
    [ValidateSet("replay", "history", "monitor", "interaction", "record")]
    [string]$Mode = "replay",
    [string]$Author = "",
    [string]$Username = "",
    [int]$Port = 2024,
    [string]$OutputDir = "downloads/live_data",
    [switch]$Download,
    [int]$MaxItems = 0,
    [double]$Delay = 0.5,
    [double]$Interval = 1.0,
    [int]$Duration = 0,
    [ValidateSet("all", "json", "csv")]
    [string]$Format = "all"
)

$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$baseUrl = "http://127.0.0.1:$Port"

Write-Host "========================================================================" -ForegroundColor Cyan
Write-Host "       微信视频号 - 直播数据获取与实时互动监听 (PowerShell)" -ForegroundColor Cyan
Write-Host "========================================================================" -ForegroundColor Cyan

# 1. 检查本地服务状态
try {
    $statusResp = Invoke-RestMethod -Uri "$baseUrl/api/channels/status" -Method Get -TimeoutSec 5
    $statusData = $statusResp.data
    $readyClients = if ($statusData.ready_clients -ne $null) { $statusData.ready_clients } else { 0 }
    $liveReady = if ($statusData.live_ready_clients -ne $null) { $statusData.live_ready_clients } else { 0 }
    Write-Host "[*] wx_channel 服务连接正常 | API 就绪: $readyClients | 直播回放就绪: $liveReady" -ForegroundColor Green
    if ($readyClients -eq 0) {
        Write-Host "[!] 警告: 当前没有 API 就绪的微信客户端，请在微信中打开视频号博主主页或直播间。" -ForegroundColor Yellow
    }
} catch {
    Write-Host "[!] 无法连接到本地 wx_channel 服务: $_" -ForegroundColor Red
    Write-Host "    请确认 wx_channel.exe 是否已在运行，且端口为 $Port"
    exit 1
}

if (-not (Test-Path $OutputDir)) {
    New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
}

function Clean-HtmlTags([string]$raw) {
    if (-not $raw) { return "" }
    $clean = $raw -replace "<[^>]+>", ""
    $clean = $clean.Replace("&nbsp;", " ").Replace("&amp;", "&").Replace("&lt;", "<").Replace("&gt;", ">")
    return $clean.Trim()
}

function Format-Duration([int]$sec) {
    if ($sec -le 0) { return "00:00:00" }
    $ts = [TimeSpan]::FromSeconds($sec)
    return "{0:D2}:{1:D2}:{2:D2}" -f [int]$ts.TotalHours, $ts.Minutes, $ts.Seconds
}

# ==================== 模式: 直播历史与回放 ====================
if ($Mode -in @("replay", "history")) {
    if (-not $Username -and -not $Author) {
        Write-Host "[-] 错误: 请指定博主名称 (-Author) 或 Username (-Username)" -ForegroundColor Red
        exit 1
    }

    $authorName = $Author
    if (-not $Username -and $Author) {
        Write-Host "[*] 正在搜索博主: $Author ..." -ForegroundColor Cyan
        $encoded = [System.Uri]::EscapeDataString($Author)
        $searchResp = Invoke-RestMethod -Uri "$baseUrl/api/channels/contact/search?keyword=$encoded&type=1" -Method Get
        $contacts = if ($searchResp.data.contactList) { $searchResp.data.contactList } else { $searchResp.data.list }
        if (-not $contacts -or $contacts.Count -eq 0) {
            Write-Host "[-] 未搜索到与 '$Author' 相关的视频号账号，请尝试直接提供 -Username 参数。" -ForegroundColor Red
            exit 1
        }
        $target = $contacts[0]
        if ($target.contact) { $target = $target.contact }
        $Username = $target.username
        $authorName = $target.nickname
        Write-Host "[+] 成功匹配博主: $authorName (ID: $Username)" -ForegroundColor Green
    }

    if (-not $authorName) { $authorName = $Username }

    Write-Host "[*] 开始抓取账号直播历史 (Username: $Username) ..." -ForegroundColor Cyan
    $nextMarker = ""
    $page = 1
    $allSessions = [System.Collections.Generic.List[PSCustomObject]]::new()
    $seenIds = [System.Collections.Generic.HashSet[string]]::new()

    while ($true) {
        $body = @{
            username = $Username
            next_marker = $nextMarker
            page = $page
            page_size = 20
        } | ConvertTo-Json

        $resp = Invoke-RestMethod -Uri "$baseUrl/api/channels/contact/live/list" -Method Post -Body $body -ContentType "application/json; charset=utf-8"
        $rawList = if ($resp.data.object) { $resp.data.object } else { $resp.data.list }
        if (-not $rawList -or $rawList.Count -eq 0) {
            if ($page -eq 1) {
                Write-Host "[!] 未查询到任何历史直播记录 (该博主可能未开启直播回放或未曾开播)" -ForegroundColor Yellow
            }
            break
        }

        $newCount = 0
        foreach ($item in $rawList) {
            $liveInfo = $item.liveInfo
            $mediaList = $item.objectDesc.media
            $media = if ($mediaList -and $mediaList.Count -gt 0) { $mediaList[0] } else { $null }

            $liveId = [string]($liveInfo.liveId)
            if (-not $liveId) { $liveId = [string]($item.id) }
            if (-not $liveId -or $seenIds.Contains($liveId)) { continue }

            $seenIds.Add($liveId) | Out-Null
            $newCount++

            $startTs = [int64]($liveInfo.startTime)
            $endTs = [int64]($liveInfo.endTime)
            $durationSec = [int]($liveInfo.duration)
            if ($durationSec -le 0 -and $media -and $media.spec -and $media.spec.Count -gt 0) {
                $durationSec = [int]($media.spec[0].durationMs / 1000)
            }

            $startTimeStr = if ($startTs -gt 0) { [DateTimeOffset]::FromUnixTimeSeconds($startTs).ToLocalTime().ToString("yyyy-MM-dd HH:mm:ss") } else { "" }
            $endTimeStr = if ($endTs -gt 0) { [DateTimeOffset]::FromUnixTimeSeconds($endTs).ToLocalTime().ToString("yyyy-MM-dd HH:mm:ss") } else { "" }

            $urlBase = if ($media) { [string]$media.url } else { "" }
            $urlToken = if ($media) { [string]$media.urlToken } else { "" }
            $fullReplayUrl = $urlBase
            if ($urlBase -and $urlToken -and -not $urlBase.Contains("token=")) {
                $sep = if ($urlBase.Contains("?")) { "&" } else { "?" }
                $fullReplayUrl = "$urlBase$sep" + "token=$urlToken"
            }

            $decodeKey = if ($media) { [string]$media.decodeKey } else { "" }
            $fileSize = if ($media) { [int64]$media.fileSize } else { 0 }
            $fileSizeMb = [Math]::Round($fileSize / 1048576.0, 2)

            $onlineCount = [int]($liveInfo.participantCount)
            if ($onlineCount -le 0) { $onlineCount = [int]($liveInfo.onlineCount) }
            if ($onlineCount -le 0) { $onlineCount = [int]($liveInfo.totalViewerCount) }

            $sessionObj = [PSCustomObject]@{
                live_id = $liveId
                object_id = [string]$item.id
                title = Clean-HtmlTags ([string]$item.objectDesc.description)
                author = $authorName
                start_time = $startTimeStr
                end_time = $endTimeStr
                duration_seconds = $durationSec
                duration_formatted = Format-Duration $durationSec
                online_count = $onlineCount
                like_count = [int]($liveInfo.likeCount)
                has_replay = [bool]($fullReplayUrl)
                replay_url = $fullReplayUrl
                decode_key = $decodeKey
                file_size_mb = $fileSizeMb
                cover_url = if ($media) { [string]$media.thumbUrl } else { "" }
            }
            $allSessions.Add($sessionObj)

            if ($MaxItems -gt 0 -and $allSessions.Count -ge $MaxItems) { break }
        }

        Write-Host "    第 $page 页获取 $($rawList.Count) 场，新增 $newCount 场，累计: $($allSessions.Count) 场" -ForegroundColor Gray

        if ($MaxItems -gt 0 -and $allSessions.Count -ge $MaxItems) { break }
        $continueFlag = $resp.data.continueFlag
        $lastBuffer = $resp.data.lastBuffer
        if (-not $continueFlag -or -not $lastBuffer -or $newCount -eq 0) { break }

        $nextMarker = $lastBuffer
        $page++
        Start-Sleep -Seconds $Delay
    }

    if ($allSessions.Count -eq 0) {
        Write-Host "[!] 未获取到任何直播场次。" -ForegroundColor Yellow
        exit 0
    }

    $sanitized = $authorName -replace '[\\/:*?"<>|\r\n\t]', '_'
    $tsTag = Get-Date -Format "yyyyMMdd_HHmmss"
    $prefix = "${sanitized}_live_history_${tsTag}"

    # 导出 JSON
    if ($Format -in @("all", "json")) {
        $jsonPath = Join-Path $OutputDir "${prefix}.json"
        $jsonPayload = @{
            author = $authorName
            export_time = (Get-Date).ToString("yyyy-MM-dd HH:mm:ss")
            total_sessions = $allSessions.Count
            sessions = $allSessions
        }
        $jsonPayload | ConvertTo-Json -Depth 6 | Set-Content -Path $jsonPath -Encoding UTF8
        Write-Host "[✓] 直播历史 JSON 已导出: $jsonPath" -ForegroundColor Green
    }

    # 导出 CSV (UTF-8 BOM)
    if ($Format -in @("all", "csv")) {
        $csvPath = Join-Path $OutputDir "${prefix}.csv"
        $lines = [System.Collections.Generic.List[string]]::new()
        $lines.Add("场次ID,直播主题,开播时间,结束时间,直播时长,总场观/在线人数,点赞总量,是否开启回放,回放大小(MB),回放直链,解密Key,封面URL")
        foreach ($s in $allSessions) {
            $hasRep = if ($s.has_replay) { "是" } else { "否" }
            $escapedTitle = '"' + ($s.title -replace '"', '""') + '"'
            $lines.Add("$($s.live_id),$escapedTitle,$($s.start_time),$($s.end_time),$($s.duration_formatted),$($s.online_count),$($s.like_count),$hasRep,$($s.file_size_mb),$($s.replay_url),$($s.decode_key),$($s.cover_url)")
        }
        [System.IO.File]::WriteAllLines($csvPath, $lines, [System.Text.Encoding]::UTF8)
        Write-Host "[✓] 直播历史 CSV (Excel兼容) 已导出: $csvPath" -ForegroundColor Green
    }

    if ($Download) {
        Write-Host "`n[*] 正在提交回放视频下载任务 ..." -ForegroundColor Cyan
        $dlCount = 0
        foreach ($s in $allSessions) {
            if (-not $s.has_replay) { continue }
            $dlPayload = @{
                videoId = "live_replay_" + $s.live_id
                url = $s.replay_url
                videoUrl = $s.replay_url
                decryptKey = $s.decode_key
                title = "【直播回放】" + $s.title
                author = $s.author
                coverUrl = $s.cover_url
            } | ConvertTo-Json
            try {
                $dlResp = Invoke-RestMethod -Uri "$baseUrl/__wx_channels_api/download_video" -Method Post -Body $dlPayload -ContentType "application/json; charset=utf-8"
                if ($dlResp.success) {
                    Write-Host "    [+] 已提交下载: $($s.title) (大小: $($s.file_size_mb) MB)" -ForegroundColor Green
                    $dlCount++
                }
            } catch {
                Write-Host "    [-] 提交下载失败 ($($s.title)): $_" -ForegroundColor Red
            }
        }
        Write-Host "[✓] 已成功提交 $dlCount 个直播回放下载任务至后台队列！" -ForegroundColor Green
    }
}

# ==================== 模式: 实时互动与弹幕监听 ====================
elseif ($Mode -in @("monitor", "interaction")) {
    Write-Host "[*] 启动直播间实时互动监听引擎 (轮询: ${Interval}s) ..." -ForegroundColor Cyan
    Write-Host "[*] 请在微信电脑端打开直播间，按 Ctrl+C 停止监听并导出复盘数据。`n" -ForegroundColor Yellow

    $startTime = Get-Date
    $seenMsgIds = [System.Collections.Generic.HashSet[string]]::new()
    $collectedMsgs = [System.Collections.Generic.List[PSCustomObject]]::new()
    $lastLiveInfo = $null

    try {
        while ($true) {
            if ($Duration -gt 0 -and ((Get-Date) - $startTime).TotalSeconds -ge $Duration) {
                Write-Host "`n[*] 达到设定监听时长 ($Duration 秒)，自动停止。" -ForegroundColor Cyan
                break
            }

            try {
                $resp = Invoke-RestMethod -Uri "$baseUrl/api/channels/live/interaction" -Method Get -TimeoutSec 5
            } catch {
                Start-Sleep -Seconds $Interval
                continue
            }

            $data = $resp.data
            if (-not $data -or -not $data.liveId) {
                $elapsed = [int]((Get-Date) - $startTime).TotalSeconds
                Write-Host "`r[-] 等待微信打开直播间... (${elapsed}s)   " -NoNewline
                Start-Sleep -Seconds $Interval
                continue
            }

            $lastLiveInfo = $data
            $anchor = [string]$data.anchor
            $title = [string]$data.title
            $online = [int]$data.onlineCount
            $likes = [int]$data.likeCount
            Write-Host "`r[🔴正在直播] 主播: $anchor | 在线: $online 人 | 点赞: $likes | 标题: $title" -ForegroundColor Magenta

            $msgs = $data.messages
            if ($msgs) {
                foreach ($m in $msgs) {
                    $mid = [string]$m.id
                    if (-not $mid) { $mid = "$($m.type)_$($m.timestamp)_$($m.nickname)_$($m.content)" }
                    if ($seenMsgIds.Contains($mid)) { continue }
                    $seenMsgIds.Add($mid) | Out-Null
                    $collectedMsgs.Add($m)

                    $mType = [string]$m.type
                    $nick = [string]$m.nickname
                    $content = [string]$m.content
                    $tStr = if ($m.timestamp) { [DateTimeOffset]::FromUnixTimeSeconds([int64]$m.timestamp).ToLocalTime().ToString("HH:mm:ss") } else { (Get-Date -Format "HH:mm:ss") }

                    switch ($mType) {
                        "danmaku" { Write-Host "  [$tStr] 💬 弹幕 | $nick: $content" -ForegroundColor Gray }
                        "like"    { Write-Host "  [$tStr] ❤️ 点赞 | $nick 点赞了" -ForegroundColor Red }
                        "enter"   { Write-Host "  [$tStr] 👋 进房 | $nick 进来了" -ForegroundColor Yellow }
                        "gift"    { Write-Host "  [$tStr] 🎁 送礼 | $nick 送出 $($m.giftName) x$($m.giftCount)" -ForegroundColor Green }
                        "product" { Write-Host "  [$tStr] 🛒 橱窗 | 正在讲解: $content" -ForegroundColor Cyan }
                        "follow"  { Write-Host "  [$tStr] ⭐ 关注 | $nick 关注了主播" -ForegroundColor DarkYellow }
                    }
                }
            }
            Start-Sleep -Seconds $Interval
        }
    } catch {
        Write-Host "`n[*] 监听中断，开始导出复盘数据..." -ForegroundColor Yellow
    }

    # 导出互动 CSV
    $liveId = if ($lastLiveInfo -and $lastLiveInfo.liveId) { [string]$lastLiveInfo.liveId } else { "live_" + [int]((Get-Date).Ticks / 10000000) }
    $anchorName = if ($lastLiveInfo -and $lastLiveInfo.anchor) { [string]$lastLiveInfo.anchor } else { "主播" }
    $tsTag = Get-Date -Format "yyyyMMdd_HHmmss"
    $csvPath = Join-Path $OutputDir "${anchorName}_${liveId}_${tsTag}_interaction.csv"

    $lines = [System.Collections.Generic.List[string]]::new()
    $lines.Add("消息ID,事件类型,发生时间,观众昵称,互动发言/内容,礼物名称,礼物数量,点赞次数")
    foreach ($m in $collectedMsgs) {
        $tStr = if ($m.timestamp) { [DateTimeOffset]::FromUnixTimeSeconds([int64]$m.timestamp).ToLocalTime().ToString("yyyy-MM-dd HH:mm:ss") } else { "" }
        $escapedContent = '"' + ($m.content -replace '"', '""') + '"'
        $lines.Add("$($m.id),$($m.type),$tStr,$($m.nickname),$escapedContent,$($m.giftName),$($m.giftCount),$($m.likeCount)")
    }
    [System.IO.File]::WriteAllLines($csvPath, $lines, [System.Text.Encoding]::UTF8)
    Write-Host "`n[✓] 直播互动明细已导出: $csvPath (共 $($collectedMsgs.Count) 条互动记录)" -ForegroundColor Green
}

# ==================== 模式: 直播录制 ====================
elseif ($Mode -eq "record") {
    Write-Host "[*] 正在准备录制当前直播间..." -ForegroundColor Cyan
    try {
        $resp = Invoke-RestMethod -Uri "$baseUrl/api/channels/live/interaction" -Method Get -TimeoutSec 5
        $data = $resp.data
        if (-not $data -or -not $data.streamUrl) {
            Write-Host "[-] 未在微信中检测到活跃的直播流地址，请确保已打开视频号直播间！" -ForegroundColor Red
            exit 1
        }
        $recPayload = @{
            videoId = "live_rec_" + $data.liveId
            streamUrl = $data.streamUrl
            title = if ($data.title) { $data.title } else { "实时直播录制" }
            author = if ($data.anchor) { $data.anchor } else { "主播" }
        } | ConvertTo-Json

        $recResp = Invoke-RestMethod -Uri "$baseUrl/__wx_channels_api/download_live" -Method Post -Body $recPayload -ContentType "application/json; charset=utf-8"
        if ($recResp.success) {
            Write-Host "[✓] 直播录制任务已成功启动！保存路径: $($recResp.path)" -ForegroundColor Green
        } else {
            Write-Host "[-] 启动录制失败: $($recResp.error)" -ForegroundColor Red
        }
    } catch {
        Write-Host "[-] 录制请求发生错误: $_" -ForegroundColor Red
    }
}
