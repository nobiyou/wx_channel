<#
.SYNOPSIS
    微信视频号 - 评论区全量树形结构抓取与舆情受众数据分析 PowerShell 脚本
.DESCRIPTION
    递归分页抓取视频全部一级根评论及二级子回复，构建树形拓扑结构。
    内置舆情情感分类、受众意图挖掘（购买咨询/痛点求助/正面认同/避坑质疑）、
    爆款神评排行 Top 10、受众 IP 地域分布，并导出 树形 JSON、Excel 兼容 UTF-8 BOM CSV 及分析报告。
.EXAMPLE
    .\scripts\crawl-comments.ps1 -ObjectId "export_xxx" -NonceId "xxx"
    .\scripts\crawl-comments.ps1 -Url "https://weixin.qq.com/sph/xxx"
    .\scripts\crawl-comments.ps1 -Url "https://weixin.qq.com/sph/xxx" -Format all
#>

param(
    [string]$ObjectId = "",
    [string]$NonceId = "",
    [string]$Url = "",
    [switch]$Latest,
    [string]$Title = "",
    [string]$Author = "",
    [int]$Port = 2026,
    [string]$OutputDir = "downloads/comments",
    [ValidateSet("auto", "direct", "job")]
    [string]$Mode = "auto",
    [int]$MaxPages = 0,
    [ValidateSet("all", "json", "csv", "report")]
    [string]$Format = "all"
)

$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8

$baseUrl = "http://127.0.0.1:$Port"

if (-not $ObjectId -and -not $Url -and -not $Latest) {
    Write-Host "[-] 错误: 请至少提供 -ObjectId、-Url 或 -Latest 其中之一。" -ForegroundColor Red
    Write-Host "    例如: .\scripts\crawl-comments.ps1 -ObjectId `"export_xxx`" -NonceId `"xxx`""
    Write-Host "    例如: .\scripts\crawl-comments.ps1 -Url `"https://weixin.qq.com/sph/xxx`""
    Write-Host "    例如: .\scripts\crawl-comments.ps1 -Latest (自动采集微信最近打开的视频)" -ForegroundColor Yellow
    exit 1
}

Write-Host "========================================================================" -ForegroundColor Cyan
Write-Host "       微信视频号 - 评论区全量树形抓取 & 舆情受众数据分析 (PowerShell)" -ForegroundColor Cyan
Write-Host "========================================================================" -ForegroundColor Cyan

# 1. 检查本地服务状态
try {
    $statusResp = Invoke-RestMethod -Uri "$baseUrl/api/channels/status" -Method Get -TimeoutSec 5
    $statusData = if ($statusResp.data) { $statusResp.data } else { $statusResp }
    $clientList = @(if ($statusData.client_list) { $statusData.client_list } else { $statusData.clients })
    $readyClients = @($clientList | Where-Object { $_.api_ready -eq $true })
    $totalClients = if ($statusData.clients -is [int]) { $statusData.clients } else { $clientList.Count }
    Write-Host "[*] wx_channel 服务正常运行 | 在线客户端: $totalClients (API 就绪: $($readyClients.Count))" -ForegroundColor Green
    if ($readyClients.Count -eq 0) {
        Write-Host "[!] 警告: 当前没有 API 就绪的微信视频号客户端，请在微信中打开视频号。" -ForegroundColor Yellow
    }
} catch {
    Write-Host "[!] 无法连接到本地 wx_channel 服务: $_" -ForegroundColor Red
    Write-Host "    请确认 wx_channel.exe 是否已在运行，且 API 端口为 $Port"
    exit 1
}

# 2. 联调获取/解析视频号信息 (支持 -Url 自动解析，或 -ObjectId 反查)
$videoDetails = [ordered]@{
    object_id        = $ObjectId
    nonce_id         = $NonceId
    title            = $Title
    author           = $Author
    author_id        = ""
    author_avatar    = ""
    author_auth      = ""
    author_signature = ""
    create_time      = 0
    publish_time     = ""
    like_count       = 0
    forward_count    = 0
    fav_count        = 0
    comment_count    = 0
    read_count       = 0
    duration_seconds = 0
    resolution       = ""
    cover_url        = ""
    download_url     = ""
    decode_key       = ""
    file_size        = 0
}

function Populate-VideoDetails($obj) {
    if (-not $obj) { return }
    if ($obj.id -or $obj.objectId) {
        $script:ObjectId = if ($obj.id) { [string]$obj.id } else { [string]$obj.objectId }
        $script:videoDetails.object_id = $script:ObjectId
    }
    if ($obj.objectNonceId -or $obj.nonceId) {
        $script:NonceId = if ($obj.objectNonceId) { [string]$obj.objectNonceId } else { [string]$obj.nonceId }
        $script:videoDetails.nonce_id = $script:NonceId
    }
    $desc = if ($obj.objectDesc -and $obj.objectDesc.description) { $obj.objectDesc.description } elseif ($obj.description) { $obj.description } else { $obj.title }
    if ($desc) {
        $script:Title = [string]$desc
        $script:videoDetails.title = $script:Title
    }
    $contact = if ($obj.contact) { $obj.contact } else { $null }
    $nick = if ($contact -and $contact.nickname) { $contact.nickname } elseif ($obj.nickname) { $obj.nickname } else { "" }
    if ($nick) {
        $script:Author = [string]$nick
        $script:videoDetails.author = $script:Author
    }
    if ($contact) {
        if ($contact.username) { $script:videoDetails.author_id = [string]$contact.username }
        if ($contact.headUrl) { $script:videoDetails.author_avatar = [string]$contact.headUrl }
        if ($contact.authProfession) { $script:videoDetails.author_auth = [string]$contact.authProfession }
        if ($contact.signature) { $script:videoDetails.author_signature = [string]$contact.signature }
    } elseif ($obj.username) {
        $script:videoDetails.author_id = [string]$obj.username
    }
    if ($obj.createtime) {
        $script:videoDetails.create_time = [int64]$obj.createtime
        $script:videoDetails.publish_time = Format-UnixTime $script:videoDetails.create_time
    }
    if ($obj.likeCount) { $script:videoDetails.like_count = [int]$obj.likeCount }
    if ($obj.forwardCount) { $script:videoDetails.forward_count = [int]$obj.forwardCount }
    if ($obj.favCount) { $script:videoDetails.fav_count = [int]$obj.favCount }
    if ($obj.commentCount) { $script:videoDetails.comment_count = [int]$obj.commentCount }
    if ($obj.readCount) { $script:videoDetails.read_count = [int]$obj.readCount }

    # 多媒体信息
    $media = $null
    if ($obj.objectDesc -and $obj.objectDesc.media) {
        if ($obj.objectDesc.media -is [System.Array] -and $obj.objectDesc.media.Count -gt 0) {
            $media = $obj.objectDesc.media[0]
        } elseif ($obj.objectDesc.media) {
            $media = $obj.objectDesc.media
        }
    }
    if ($media) {
        if ($media.videoPlayLen) { $script:videoDetails.duration_seconds = [int]$media.videoPlayLen }
        if ($media.videoResolution) { $script:videoDetails.resolution = [string]$media.videoResolution }
        if ($media.thumbUrl) { $script:videoDetails.cover_url = [string]$media.thumbUrl }
        if ($media.url) { $script:videoDetails.download_url = [string]$media.url }
        if ($media.decodeKey) { $script:videoDetails.decode_key = [string]$media.decodeKey }
        if ($media.fileSize) { $script:videoDetails.file_size = [int64]$media.fileSize }
    }
}

function Resolve-VideoLatest {
    try {
        $browse = Invoke-RestMethod -Uri "$baseUrl/api/browse?page=1&pageSize=1" -Method Get -TimeoutSec 10
        if ($browse.data -and $browse.data.items -and $browse.data.items.Count -gt 0) {
            $first = $browse.data.items[0]
            $script:ObjectId = [string]$first.id
            $script:Title = [string]$first.title
            $script:Author = [string]$first.author
            $script:videoDetails.object_id = $script:ObjectId
            $script:videoDetails.title = $script:Title
            $script:videoDetails.author = $script:Author
            if ($first.videoUrl) { $script:videoDetails.download_url = [string]$first.videoUrl }
            if ($first.decryptKey) { $script:videoDetails.decode_key = [string]$first.decryptKey }
            if ($first.coverUrl) { $script:videoDetails.cover_url = [string]$first.coverUrl }
            if ($first.duration) { $script:videoDetails.duration_seconds = [int]([Math]::Round($first.duration / 1000)) }
            if ($first.size) { $script:videoDetails.file_size = [int64]$first.size }
            if ($first.likeCount) { $script:videoDetails.like_count = [int]$first.likeCount }
            if ($first.commentCount) { $script:videoDetails.comment_count = [int]$first.commentCount }
            if ($first.favCount) { $script:videoDetails.fav_count = [int]$first.favCount }
            if ($first.forwardCount) { $script:videoDetails.forward_count = [int]$first.forwardCount }
            Write-Host "[+] 自动捕获到微信最近打开的视频: 《$Title》 | ID: $ObjectId | 作者: $Author" -ForegroundColor Green

            # 进一步通过 feed/profile 反查完整 nonce_id 及发布时间等元数据
            try {
                $profileUrl = "$baseUrl/api/channels/feed/profile?object_id=$([Uri]::EscapeDataString($script:ObjectId))"
                $pResp = Invoke-RestMethod -Uri $profileUrl -Method Get -TimeoutSec 15
                if ($pResp.code -eq 0 -and $pResp.data) {
                    $obj = if ($pResp.data.object) { $pResp.data.object } else { $pResp.data }
                    Populate-VideoDetails $obj
                }
            } catch {}

            if (-not $script:NonceId) {
                $script:NonceId = "_0_0_0_0"
                $script:videoDetails.nonce_id = $script:NonceId
            }
            return $true
        }
    } catch {
        Write-Host "[-] 获取微信最近浏览视频失败: $_" -ForegroundColor Yellow
    }
    return $false
}

if ($Latest) {
    if (-not (Resolve-VideoLatest)) {
        Write-Host "[-] 错误: 未能在抓包历史中找到最近浏览的视频，请先在微信中打开该视频。" -ForegroundColor Red
        exit 1
    }
} elseif ($Url) {
    Write-Host "[*] 正在解析视频分享链接并联调视频号详情: $Url ..." -ForegroundColor Cyan
    $resolved = $false
    try {
        $profileUrl = "$baseUrl/api/channels/feed/profile?url=$([Uri]::EscapeDataString($Url))"
        $pResp = Invoke-RestMethod -Uri $profileUrl -Method Get -TimeoutSec 30
        if ($pResp.code -eq 0 -and $pResp.data) {
            $obj = if ($pResp.data.object) { $pResp.data.object } else { $pResp.data }
            Populate-VideoDetails $obj
            if ($ObjectId) {
                Write-Host "[+] 视频号信息解析成功: 《$Title》 | ID: $ObjectId | 作者: $Author" -ForegroundColor Green
                $resolved = $true
            }
        }
    } catch {
        Write-Host "[-] /feed/profile 解析尝试未果，尝试 /share/resolve ..." -ForegroundColor Yellow
    }

    if (-not $resolved) {
        try {
            $resolveBody = @{ urls = @($Url) } | ConvertTo-Json
            $sResp = Invoke-RestMethod -Uri "$baseUrl/api/channels/share/resolve" -Method Post -Body $resolveBody -ContentType "application/json; charset=utf-8" -TimeoutSec 30
            if ($sResp.code -eq 0 -and $sResp.data.resolved -and $sResp.data.resolved.Count -gt 0) {
                $first = $sResp.data.resolved[0]
                $ObjectId = $first.id
                if (-not $Title) { $Title = $first.title }
                if (-not $Author) { $Author = $first.authorName }
                $videoDetails.object_id = $ObjectId
                $videoDetails.title = $Title
                $videoDetails.author = $Author
                if ($first.url) { $videoDetails.download_url = [string]$first.url }
                if ($first.key) { $videoDetails.decode_key = [string]$first.key }
                if ($first.coverUrl) { $videoDetails.cover_url = [string]$first.coverUrl }
                if ($first.resolution) { $videoDetails.resolution = [string]$first.resolution }
                if ($first.durationMs) { $videoDetails.duration_seconds = [int]([Math]::Round($first.durationMs / 1000)) }
                Write-Host "[+] 视频号分享批量解析成功: 《$Title》 | ID: $ObjectId | 作者: $Author" -ForegroundColor Green
                $resolved = $true
            }
        } catch {
            Write-Host "[-] /share/resolve 尝试失败: $_" -ForegroundColor Yellow
        }
    }

    if (-not $ObjectId) {
        Write-Host "[-] 提示: 微信短链 (sph/xxx) 需在微信端内打开。" -ForegroundColor Yellow
        Write-Host "    请在微信中将该链接发送至「文件传输助手」并点击打开该视频，系统将自动拦截！" -ForegroundColor Cyan
        Write-Host "    打开后，可直接运行: .\scripts\crawl-comments.ps1 -Latest 即可一键全量采集！" -ForegroundColor Green
        exit 1
    }
} elseif ($ObjectId) {
    # 仅提供 ObjectId 时，主动联调 /api/channels/feed/profile 反查完整视频号信息
    Write-Host "[*] 正在通过视频 ID 联调采集视频号信息: $ObjectId ..." -ForegroundColor Cyan
    try {
        $profileUrl = "$baseUrl/api/channels/feed/profile?object_id=$([Uri]::EscapeDataString($ObjectId))"
        if ($NonceId) { $profileUrl += "&nonce_id=$([Uri]::EscapeDataString($NonceId))" }
        $pResp = Invoke-RestMethod -Uri $profileUrl -Method Get -TimeoutSec 30
        if ($pResp.code -eq 0 -and $pResp.data) {
            $obj = if ($pResp.data.object) { $pResp.data.object } else { $pResp.data }
            Populate-VideoDetails $obj
            Write-Host "[+] 视频号信息反查成功: 《$Title》 | ID: $ObjectId | 作者: $Author" -ForegroundColor Green
        }
    } catch {
        Write-Host "[-] 视频号信息反查跳过 (将仅使用传入的基础 ID 参数): $_" -ForegroundColor Yellow
    }
}

if (-not $Title) { $Title = "video_" + $ObjectId.Substring(0, [Math]::Min(16, $ObjectId.Length)) }
if (-not $Author) { $Author = "author" }
$videoDetails.title = $Title
$videoDetails.author = $Author

# 3. 辅助分析与清洗函数
function Clean-Text([string]$text) {
    if (-not $text) { return "" }
    return ($text -replace "`r", " " -replace "`n", " " -replace "\s+", " ").Trim()
}

function Format-UnixTime([int64]$ts) {
    if ($ts -le 0) { return "" }
    try {
        return ([DateTimeOffset]::FromUnixTimeSeconds($ts).ToLocalTime()).ToString("yyyy-MM-dd HH:mm:ss")
    } catch {
        return "$ts"
    }
}

function Analyze-CommentText([string]$content) {
    $cleaned = Clean-Text $content
    $purchasePatterns = @("多少钱", "哪里买", "怎么买", "怎么买到", "求链接", "有链接", "链接在哪", "求推荐", "已拍", "已下单", "想要", "想买", "什么牌子", "什么型号", "在哪买", "怎么联系", "价格", "私信", "私我", "橱窗", "店铺", "多少米", "怎么加盟")
    $painPatterns = @("怎么做", "怎么弄", "怎么用", "怎么解决", "求教", "求问", "请问", "为什么", "有效果吗", "有效吗", "真的假的", "靠谱吗", "有副作用吗", "小白", "新手", "没懂", "看不懂", "求指导", "有教程吗", "报错", "不行啊", "求助")
    $positivePatterns = @("太棒了", "学到了", "非常实用", "有用", "厉害", "讲得好", "支持", "感谢分享", "良心", "佩服", "收藏了", "赞", "真好", "太绝了", "牛", "大佬", "喜欢", "干货", "满分", "正能量", "好看", "好听", "专业")
    $negativePatterns = @("骗人", "坑", "踩雷", "不好用", "差评", "假的", "割韭菜", "垃圾", "吹牛", "忽悠", "夸大", "千万别买", "后悔", "无语", "智商税", "根本不行", "广告", "太贵", "骗子", "退货", "胡说")

    $hasPurchase = $false
    $matchedKeywords = [System.Collections.Generic.List[string]]::new()

    foreach ($p in $purchasePatterns) {
        if ($cleaned -like "*$p*") {
            $hasPurchase = $true
            $matchedKeywords.Add($p)
        }
    }
    foreach ($p in $painPatterns) {
        if ($cleaned -like "*$p*") { $matchedKeywords.Add($p) }
    }
    foreach ($p in $positivePatterns) {
        if ($cleaned -like "*$p*") { $matchedKeywords.Add($p) }
    }
    foreach ($p in $negativePatterns) {
        if ($cleaned -like "*$p*") { $matchedKeywords.Add($p) }
    }

    $intent = "日常闲聊/打卡"
    $sentiment = "中性互动"

    if ($hasPurchase) {
        $intent = "购买/咨询意向"
        $sentiment = "疑问/痛点"
    } elseif ($matchedKeywords | Where-Object { $painPatterns -contains $_ }) {
        $intent = "痛点/求助提问"
        $sentiment = "疑问/痛点"
    } elseif ($matchedKeywords | Where-Object { $negativePatterns -contains $_ }) {
        $intent = "避坑/负面质疑"
        $sentiment = "负面质疑/吐槽"
    } elseif ($matchedKeywords | Where-Object { $positivePatterns -contains $_ }) {
        $intent = "正向夸赞/认同"
        $sentiment = "正向夸赞"
    } elseif ($cleaned -match "(\?|？|怎么|为何|求)") {
        $intent = "痛点/求助提问"
        $sentiment = "疑问/痛点"
    }

    return @{
        sentiment = $sentiment
        intent = $intent
        has_purchase_intent = $hasPurchase
        keywords = ($matchedKeywords | Select-Object -Unique -First 5)
    }
}

function Parse-CommentNode($it, [int]$level, [string]$rootId, [string]$authorNick = "", [string]$authorUser = "") {
    $cid = [string]$it.commentId
    $authorId = [string]$it.username
    $nick = if ($it.nickname) { [string]$it.nickname } else { "热心网友" }
    $content = Clean-Text ([string]$it.content)
    $ts = [int64]$it.createtime
    $likes = [int]$it.likeCount
    $expand = [int]$it.expandCommentCount
    $replyCid = [string]$it.replyCommentId
    $replyContent = Clean-Text ([string]$it.replyContent)
    $headUrl = [string]$it.headUrl
    $dispFlag = [int]$it.displayFlag
    $extFlag = [int]$it.extFlag

    $isPinned = ($dispFlag -band 1) -ne 0
    $isAuthorLiked = (($extFlag -band 1) -ne 0) -or (($extFlag -band 2) -ne 0) -or (($dispFlag -band 2) -ne 0)
    $isAuthorReply = ($authorNick -and $nick -eq $authorNick) -or ($authorUser -and $authorId -eq $authorUser)
    $isFinder = $authorId.StartsWith("v2_") -or $authorId.StartsWith("v1_")
    
    $region = ""
    if ($it.ipRegionInfo -and $it.ipRegionInfo.regionText) {
        $region = [string]$it.ipRegionInfo.regionText
    } elseif ($it.ipRegion) {
        $region = [string]$it.ipRegion
    }

    $analysis = Analyze-CommentText $content

    return [PSCustomObject]@{
        level = $level
        comment_id = $cid
        root_comment_id = if ($level -eq 1) { $cid } else { $rootId }
        reply_comment_id = $replyCid
        reply_content = $replyContent
        username = $authorId
        nickname = $nick
        head_url = $headUrl
        region = $region
        content = $content
        create_time = $ts
        publish_time = Format-UnixTime $ts
        like_count = $likes
        expand_comment_count = $expand
        is_pinned = $isPinned
        is_author_liked = $isAuthorLiked
        is_author_reply = $isAuthorReply
        is_finder_account = $isFinder
        sentiment = $analysis.sentiment
        intent = $analysis.intent
        has_purchase_intent = $analysis.has_purchase_intent
        keywords = $analysis.keywords
        replies = [System.Collections.Generic.List[PSCustomObject]]::new()
    }
}

# 4. 执行递归抓取
$rootComments = [System.Collections.Generic.List[PSCustomObject]]::new()
$seenRootIds = [System.Collections.Generic.HashSet[string]]::new()
$nextMarker = ""
$page = 1

Write-Host "[*] 开始递归抓取一级根评论 (视频 ID: $ObjectId) ..." -ForegroundColor Cyan

while ($true) {
    $payload = @{
        object_id = $ObjectId
        nonce_id = if ($NonceId) { $NonceId } else { "_0_0_0_0" }
        comment_id = ""
        next_marker = $nextMarker
    } | ConvertTo-Json

    Write-Host "    [-] 正在获取第 $page 页一级根评论 ..." -NoNewline -ForegroundColor Gray
    try {
        $cResp = Invoke-RestMethod -Uri "$baseUrl/api/channels/feed/comment/list" -Method Post -Body $payload -ContentType "application/json; charset=utf-8" -TimeoutSec 60
    } catch {
        Write-Host " 失败: $_" -ForegroundColor Red
        break
    }

    $data = $cResp.data
    if ($data.data) { $data = $data.data }
    $items = $data.commentInfo
    $lastBuffer = [string]$data.lastBuffer
    $newCount = 0

    if ($items) {
        foreach ($it in $items) {
            $cid = [string]$it.commentId
            if (-not $cid -or $seenRootIds.Contains($cid)) { continue }
            $seenRootIds.Add($cid) | Out-Null
            
            $rootNode = Parse-CommentNode $it 1 "" $Author ""
            if ($it.levelTwoComment) {
                foreach ($sub in $it.levelTwoComment) {
                    $subNode = Parse-CommentNode $sub 2 $cid $Author ""
                    $rootNode.replies.Add($subNode)
                }
            }
            $rootComments.Add($rootNode)
            $newCount++
        }
    }

    Write-Host " 本页新增 $newCount 条 (累计一级根评: $($rootComments.Count) 条)" -ForegroundColor Green

    if (-not $lastBuffer -or $newCount -eq 0) {
        Write-Host "[*] 一级根评论抓取完毕，共计 $($rootComments.Count) 条。" -ForegroundColor Green
        break
    }

    if ($MaxPages -gt 0 -and $page -ge $MaxPages) {
        Write-Host "[*] 已达到最大限制页数 ($MaxPages 页)，停止抓取根评论。" -ForegroundColor Yellow
        break
    }

    $nextMarker = $lastBuffer
    $page++
    Start-Sleep -Milliseconds 300
}

# 抓取二级子回复
$replyTargets = @($rootComments | Where-Object { $_.expand_comment_count -gt $_.replies.Count })
Write-Host "[*] 发现 $($replyTargets.Count) 条一级评论含有二级回复，开始递归抓取二级回复..." -ForegroundColor Cyan

$totalReplies = 0
$idx = 1
foreach ($parent in $replyTargets) {
    $parentCid = $parent.comment_id
    $replyMarker = ""
    Write-Host "    [$idx/$($replyTargets.Count)] 抓取评论 [$($parent.nickname)] 的二级回复 (预期: $($parent.expand_comment_count) 条)..." -NoNewline -ForegroundColor Gray
    $subAdded = 0

    while ($true) {
        $subPayload = @{
            object_id = $ObjectId
            nonce_id = ""
            comment_id = $parentCid
            next_marker = $replyMarker
        } | ConvertTo-Json

        try {
            $subResp = Invoke-RestMethod -Uri "$baseUrl/api/channels/feed/comment/list" -Method Post -Body $subPayload -ContentType "application/json; charset=utf-8" -TimeoutSec 60
        } catch {
            Write-Host " 失败: $_" -NoNewline -ForegroundColor Red
            break
        }

        $sData = $subResp.data
        if ($sData.data) { $sData = $sData.data }
        $subItems = $sData.commentInfo
        $subBuffer = [string]$sData.lastBuffer
        $pageAdded = 0

        if ($subItems) {
            foreach ($subIt in $subItems) {
                $scid = [string]$subIt.commentId
                $already = @($parent.replies | Where-Object { $_.comment_id -eq $scid })
                if ($already.Count -gt 0) { continue }
                $subNode = Parse-CommentNode $subIt 2 $parentCid $Author ""
                $parent.replies.Add($subNode)
                $pageAdded++
                $subAdded++
            }
        }

        if (-not $subBuffer -or $pageAdded -eq 0) { break }
        $replyMarker = $subBuffer
        Start-Sleep -Milliseconds 300
    }
    $totalReplies += $subAdded
    Write-Host " 获取到 $($parent.replies.Count) 条二级回复" -ForegroundColor Green
    $idx++
}

# 5. 舆情与受众深度分析统计
$flatList = [System.Collections.Generic.List[PSCustomObject]]::new()
foreach ($root in $rootComments) {
    $flatList.Add($root)
    foreach ($rep in $root.replies) {
        $flatList.Add($rep)
    }
}

$totalComments = $flatList.Count
$rootCount = $rootComments.Count
$replyCount = $totalComments - $rootCount
$totalLikes = ($flatList | Measure-Object -Property like_count -Sum).Sum
$maxLikes = ($flatList | Measure-Object -Property like_count -Maximum).Maximum
$avgLikes = if ($totalComments -gt 0) { [Math]::Round(($totalLikes / $totalComments), 2) } else { 0 }
$replyRatio = if ($rootCount -gt 0) { [Math]::Round(($replyCount / $rootCount), 2) } else { 0 }

$positiveCount = @($flatList | Where-Object { $_.sentiment -eq "正向夸赞" }).Count
$questionCount = @($flatList | Where-Object { $_.sentiment -eq "疑问/痛点" }).Count
$negativeCount = @($flatList | Where-Object { $_.sentiment -eq "负面质疑/吐槽" }).Count
$neutralCount  = @($flatList | Where-Object { $_.sentiment -eq "中性互动" }).Count
$purchaseLeads = @($flatList | Where-Object { $_.has_purchase_intent -eq $true })

$pinnedCount = @($flatList | Where-Object { $_.is_pinned -eq $true }).Count
$authorLikedCount = @($flatList | Where-Object { $_.is_author_liked -eq $true }).Count
$authorReplyCount = @($flatList | Where-Object { $_.is_author_reply -eq $true }).Count
$finderAccountCount = @($flatList | Where-Object { $_.is_finder_account -eq $true }).Count

$topLiked = @($flatList | Sort-Object -Property like_count -Descending | Select-Object -First 10)
$topPurchase = @($purchaseLeads | Sort-Object -Property like_count -Descending | Select-Object -First 10)
$topRegions = @($flatList | Where-Object { $_.region } | Group-Object -Property region | Sort-Object -Property Count -Descending | Select-Object -First 10)

Write-Host ""
Write-Host "========================================================================" -ForegroundColor Yellow
Write-Host "           微信视频号 - 评论区舆情与受众画像分析报告" -ForegroundColor Yellow
Write-Host "========================================================================" -ForegroundColor Yellow
Write-Host "【视频号基础信息】"
Write-Host "  • 视频标题: 《$Title》"
$authorExtra = @()
if ($videoDetails.author_auth) { $authorExtra += "认证: $($videoDetails.author_auth)" }
if ($videoDetails.author_id) { $authorExtra += "ID: $($videoDetails.author_id)" }
$authorExtraStr = if ($authorExtra.Count -gt 0) { " (" + ($authorExtra -join " | ") + ")" } else { "" }
Write-Host "  • 视频作者: $Author$authorExtraStr"
Write-Host "  • 视频 ID : $ObjectId"
if ($videoDetails.publish_time) {
    Write-Host "  • 视频发布: $($videoDetails.publish_time) | 时长: $($videoDetails.duration_seconds)秒 | 分辨率: $($videoDetails.resolution)"
}
if ($videoDetails.like_count -gt 0 -or $videoDetails.forward_count -gt 0 -or $videoDetails.fav_count -gt 0 -or $videoDetails.comment_count -gt 0) {
    Write-Host "  • 官方大盘: $($videoDetails.like_count) 点赞 | $($videoDetails.forward_count) 转发 | $($videoDetails.fav_count) 收藏 | $($videoDetails.comment_count) 评论"
}
Write-Host "------------------------------------------------------------------------"
Write-Host "【一、 互动大盘总览】"
Write-Host "  • 评论总数: $totalComments 条 (一级根评: $rootCount 条 | 二级回复: $replyCount 条)"
Write-Host "  • 裂变讨论度 (二开率): $replyRatio (每条根评平均衍生 $replyRatio 条二级讨论)"
Write-Host "  • 点赞总数: $totalLikes 赞 | 单条最高赞: $maxLikes 赞 | 平均获赞: $avgLikes 赞"
Write-Host "  • 商业转化潜质: $($purchaseLeads.Count) 条潜在购买/咨询线索"
Write-Host "------------------------------------------------------------------------"
Write-Host "【二、 互动标识与受众博主画像】"
Write-Host "  • 作者互动标记: 作者点赞 $authorLikedCount 条 | 作者置顶 $pinnedCount 条 | 作者回复 $authorReplyCount 条"
$finderPct = if ($totalComments -gt 0) { [Math]::Round(($finderAccountCount / $totalComments * 100), 1) } else { 0 }
Write-Host "  • 视频号博主受众: $finderAccountCount 条评论由已开通视频号的创作者发布 (占比 $finderPct%)"
Write-Host "------------------------------------------------------------------------"
Write-Host "【三、 舆情情感与受众意图倾向】"
$posPct = if ($totalComments -gt 0) { [Math]::Round(($positiveCount / $totalComments * 100), 1) } else { 0 }
$qPct   = if ($totalComments -gt 0) { [Math]::Round(($questionCount / $totalComments * 100), 1) } else { 0 }
$negPct = if ($totalComments -gt 0) { [Math]::Round(($negativeCount / $totalComments * 100), 1) } else { 0 }
$neuPct = if ($totalComments -gt 0) { [Math]::Round(($neutralCount / $totalComments * 100), 1) } else { 0 }
Write-Host "  • 正向夸赞/认可: $positiveCount 条 ($posPct%)" -ForegroundColor Green
Write-Host "  • 疑问/求助痛点: $questionCount 条 ($qPct%)" -ForegroundColor Cyan
Write-Host "  • 负面质疑/吐槽: $negativeCount 条 ($negPct%)" -ForegroundColor Red
Write-Host "  • 中性日常互动 : $neutralCount 条 ($neuPct%)"
Write-Host "------------------------------------------------------------------------"
Write-Host "【四、 核心受众地域分布 (Top 10)】"
foreach ($r in $topRegions) {
    Write-Host "  • $($r.Name): $($r.Count) 条"
}
Write-Host "------------------------------------------------------------------------"
Write-Host "【五、 爆款神评排行 Top 5】"
$rank = 1
foreach ($c in ($topLiked | Select-Object -First 5)) {
    $pinStr = if ($c.is_pinned) { "[置顶] " } else { "" }
    $authLikeStr = if ($c.is_author_liked) { "[作者赞过] " } else { "" }
    Write-Host "  [$rank] $pinStr$authLikeStr【$($c.like_count)赞】 $($c.nickname) ($($c.region)): “$($c.content)”" -ForegroundColor Yellow
    $rank++
}
Write-Host "========================================================================" -ForegroundColor Yellow

# 6. 数据导出
if (-not (Test-Path $OutputDir)) {
    New-Item -ItemType Directory -Path $OutputDir -Force | Out-Null
}

$cleanTitle = ($Title -replace '[\\/*?:"<>|]', '').Replace(' ', '_')
$cleanId = $ObjectId.Substring(0, [Math]::Min(16, $ObjectId.Length))
$prefix = "${cleanTitle}_${cleanId}"

# 导出树形 JSON
if ($Format -in @("all", "json")) {
    $treeJsonPath = Join-Path $OutputDir "${prefix}_comments_tree.json"
    $treeData = @{
        video_info = $videoDetails
        summary = @{
            total_comments = $totalComments
            root_count = $rootCount
            reply_count = $replyCount
            total_likes = $totalLikes
            pinned_count = $pinnedCount
            author_liked_count = $authorLikedCount
            author_reply_count = $authorReplyCount
            finder_account_count = $finderAccountCount
        }
        comment_tree = $rootComments
    }
    $jsonContent = $treeData | ConvertTo-Json -Depth 10
    [System.IO.File]::WriteAllText($treeJsonPath, $jsonContent, [System.Text.Encoding]::UTF8)
    Write-Host "[+] 已导出树形结构 JSON: $treeJsonPath" -ForegroundColor Green
}

# 导出 CSV (UTF-8 BOM 兼容 Excel)
if ($Format -in @("all", "csv")) {
    $csvPath = Join-Path $OutputDir "${prefix}_comments.csv"
    $utf8Bom = [System.Text.UTF8Encoding]::new($true)
    $writer = [System.IO.StreamWriter]::new($csvPath, $false, $utf8Bom)
    
    $writer.WriteLine("层级,评论ID,根评论ID,回复目标ID,被回复内容,评论者昵称,评论者ID,评论者头像,是否开通视频号,IP属地,评论内容,点赞数,是否置顶,作者是否点赞,是否作者回复,二级回复数,发布时间,情感倾向,用户意图,是否含购买意向,关键词")
    
    foreach ($c in $flatList) {
        $lvl = if ($c.level -eq 1) { "一级评论" } else { "二级回复" }
        $expandCount = if ($c.level -eq 1) { $c.expand_comment_count } else { 0 }
        $hasBuy = if ($c.has_purchase_intent) { "是" } else { "否" }
        $isPin = if ($c.is_pinned) { "是" } else { "否" }
        $isAuthLiked = if ($c.is_author_liked) { "是" } else { "否" }
        $isAuthRep = if ($c.is_author_reply) { "是" } else { "否" }
        $isFinder = if ($c.is_finder_account) { "是" } else { "否" }
        $kw = ($c.keywords -join "; ")

        # CSV 安全转义引号
        $safeContent = '"' + ($c.content -replace '"', '""') + '"'
        $safeReply = '"' + ($c.reply_content -replace '"', '""') + '"'
        $safeNick = '"' + ($c.nickname -replace '"', '""') + '"'
        
        $line = "$lvl,$($c.comment_id),$($c.root_comment_id),$($c.reply_comment_id),$safeReply,$safeNick,$($c.username),$($c.head_url),$isFinder,$($c.region),$safeContent,$($c.like_count),$isPin,$isAuthLiked,$isAuthRep,$expandCount,$($c.publish_time),$($c.sentiment),$($c.intent),$hasBuy,`"$kw`""
        $writer.WriteLine($line)
    }
    $writer.Close()
    Write-Host "[+] 已导出 Excel 兼容 CSV: $csvPath" -ForegroundColor Green
}

Write-Host "`n[✓] 评论区数据抓取与舆情分析全部完成！" -ForegroundColor Green
