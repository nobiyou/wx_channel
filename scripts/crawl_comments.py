#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
微信视频号 - 评论区全量树形结构与舆情受众数据分析工具
支持全量递归抓取视频全部一级根评论及二级展开回复，构建完整树形拓扑结构。
内置舆情与意图分析引擎：
1. 评论区树形结构构建 (根评论 -> 嵌套子回复)
2. 舆情情感分类 (正向夸赞、负面吐槽、疑问/痛点、中性互动)
3. 商业意图识别 (购买意向、痛点求助、求链接/询价、转化线索挖掘)
4. 爆款神评排行 Top 10、受众 IP 地域分布、活跃受众排行与核心高频热词
5. 结果自动导出为 树形 JSON、Excel 兼容 UTF-8 BOM CSV 与 舆情分析报告
"""

import sys
import os
import json
import csv
import time
import re
import argparse
import urllib.request
import urllib.parse
import urllib.error
from datetime import datetime
from collections import Counter
from pathlib import Path


# ---------------------------------------------------------
# 舆情与意图关键词模式库
# ---------------------------------------------------------
INTENT_PATTERNS = {
    "购买/咨询意向": [
        r"多少钱", r"哪里买", r"怎么买", r"怎么买到", r"求链接", r"有链接", r"链接在哪",
        r"链接发一下", r"求个链接", r"求推荐", r"求分享", r"已拍", r"已下单", r"想要", r"想买",
        r"什么牌子", r"什么型号", r"在哪买", r"怎么联系", r"价格", r"私信", r"私我",
        r"发我一份", r"橱窗", r"店铺", r"有卖吗", r"多少米", r"怎么加盟", r"带货"
    ],
    "痛点/求助提问": [
        r"怎么做", r"怎么弄", r"怎么用", r"怎么解决", r"求教", r"求问", r"请问",
        r"为什么", r"有效果吗", r"有效吗", r"真的假的", r"靠谱吗", r"有副作用吗",
        r"小白", r"新手", r"没懂", r"看不懂", r"求指导", r"有教程吗", r"有源码吗",
        r"遇到问题", r"报错", r"不行啊", r"怎么办", r"求助", r"请教"
    ],
    "正向夸赞/认同": [
        r"太棒了", r"学到了", r"非常实用", r"有用", r"厉害", r"讲得好", r"支持",
        r"感谢分享", r"良心", r"佩服", r"收藏了", r"赞", r"真好", r"太绝了",
        r"牛", r"大佬", r"喜欢", r"干货", r"通俗易懂", r"满分", r"正能量",
        r"好看", r"好听", r"神准", r"感动", r"专业", r"必须点赞", r"关注了"
    ],
    "避坑/负面质疑": [
        r"骗人", r"坑", r"踩雷", r"不好用", r"差评", r"假的", r"割韭菜",
        r"垃圾", r"吹牛", r"忽悠", r"夸大", r"千万别买", r"后悔", r"无语",
        r"智商税", r"根本不行", r"广告", r"太贵", r"骗子", r"退货", r"倒闭",
        r"恶心", r"胡说", r"别信", r"太假", r"误导"
    ]
}

STOP_WORDS = {
    "的", "了", "是", "在", "我", "有", "和", "就", "不", "人", "都", "一", "一个",
    "上", "也", "很", "到", "说", "要", "去", "你", "会", "着", "没有", "看", "好",
    "自己", "这", "款", "我们", "你们", "他", "她", "它们", "啊", "呀", "呢", "吧",
    "哦", "哈", "哈哈", "哈哈哈", "么", "吗", "啦", "这个", "那个", "什么", "怎么",
    "还是", "只是", "可以", "觉得", "感觉", "真", "太", "把", "给", "让", "被"
}


# ---------------------------------------------------------
# 网络请求与服务状态检查
# ---------------------------------------------------------
def http_get(url: str, timeout: int = 60) -> dict:
    req = urllib.request.Request(
        url,
        headers={
            "User-Agent": "wx-channel-comment-crawler/1.0",
            "Accept": "application/json",
        }
    )
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            data = resp.read().decode("utf-8")
            return json.loads(data)
    except urllib.error.HTTPError as e:
        error_body = e.read().decode("utf-8", errors="ignore")
        try:
            return json.loads(error_body)
        except Exception:
            raise RuntimeError(f"HTTP {e.code}: {e.reason}")
    except Exception as e:
        raise RuntimeError(f"请求失败 ({url}): {e}")


def http_post(url: str, json_data: dict, timeout: int = 60) -> dict:
    body = json.dumps(json_data).encode("utf-8")
    req = urllib.request.Request(
        url,
        data=body,
        headers={
            "User-Agent": "wx-channel-comment-crawler/1.0",
            "Content-Type": "application/json; charset=utf-8",
            "Accept": "application/json",
        }
    )
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            data = resp.read().decode("utf-8")
            return json.loads(data)
    except urllib.error.HTTPError as e:
        error_body = e.read().decode("utf-8", errors="ignore")
        try:
            return json.loads(error_body)
        except Exception:
            raise RuntimeError(f"HTTP {e.code}: {e.reason}")
    except Exception as e:
        raise RuntimeError(f"POST 请求失败 ({url}): {e}")


def check_status(base_url: str):
    """检查 wx_channel 本地服务及客户端就绪状态"""
    status_url = f"{base_url}/api/channels/status"
    try:
        data = http_get(status_url, timeout=5)
    except Exception as e:
        print(f"[!] 无法连接到本地 wx_channel 服务: {e}")
        print(f"    请确认 wx_channel.exe 是否已在后台启动，且 API 端口为 2026")
        sys.exit(1)

    status_data = data.get("data", {}) if isinstance(data.get("data"), dict) else data
    client_list = status_data.get("client_list", [])
    if not client_list and isinstance(status_data.get("clients"), list):
        client_list = status_data.get("clients")
    total_clients = status_data.get("clients", len(client_list)) if isinstance(status_data.get("clients"), int) else len(client_list)
    ready_clients = [c for c in client_list if c.get("api_ready")]
    print(f"[*] wx_channel 服务正常运行 | 在线客户端: {total_clients} (API 就绪: {len(ready_clients)})")
    if not ready_clients:
        print("[!] 警告: 当前没有 API 就绪的微信视频号客户端。")
        print("    请在微信中打开视频号，以使 RPC 注入管道激活。")


def resolve_video_latest(base_url: str) -> dict:
    """从本地抓包历史 (/api/browse) 自动获取最近一次在微信中打开浏览的视频"""
    browse_url = f"{base_url}/api/browse?page=1&pageSize=1"
    try:
        resp = http_get(browse_url, timeout=10)
        items = resp.get("data", {}).get("items", [])
        if items and len(items) > 0:
            first = items[0]
            obj_id = str(first.get("id", ""))
            title = str(first.get("title", ""))
            author = str(first.get("author", ""))
            print(f"[+] 自动捕获到微信最近打开的视频: 《{title[:30] or '未命名视频'}》 | ID: {obj_id} | 作者: {author}")
            detail = resolve_video_by_id(base_url, obj_id, "")
            if first.get("title") and (not detail.get("title") or detail.get("title").startswith("video_")):
                detail["title"] = first["title"]
            if first.get("author") and (not detail.get("author") or detail.get("author") == "author"):
                detail["author"] = first["author"]
            if first.get("videoUrl") and not detail.get("download_url"):
                detail["download_url"] = first["videoUrl"]
            if first.get("decryptKey") and not detail.get("decode_key"):
                detail["decode_key"] = str(first["decryptKey"])
            if first.get("coverUrl") and not detail.get("cover_url"):
                detail["cover_url"] = first["coverUrl"]
            if first.get("duration") and not detail.get("duration_seconds"):
                detail["duration_seconds"] = int(round(first["duration"] / 1000))
            if first.get("size") and not detail.get("file_size"):
                detail["file_size"] = int(first["size"])
            if first.get("likeCount") and not detail.get("like_count"):
                detail["like_count"] = int(first["likeCount"])
            if first.get("commentCount") and not detail.get("comment_count"):
                detail["comment_count"] = int(first["commentCount"])
            if first.get("favCount") and not detail.get("fav_count"):
                detail["fav_count"] = int(first["favCount"])
            if first.get("forwardCount") and not detail.get("forward_count"):
                detail["forward_count"] = int(first["forwardCount"])
            return detail
    except Exception as e:
        print(f"[!] 获取微信最近浏览视频失败: {e}")
    raise RuntimeError("无法从抓包历史获取最近浏览的视频，请先在微信中打开该视频")


def _extract_video_details(obj: dict, video_url: str = "") -> dict:
    """从接口返回的 object 字典中解析完整的视频号详情与作者元数据"""
    obj_id = obj.get("id", obj.get("objectId", ""))
    nonce_id = obj.get("objectNonceId", obj.get("nonceId", ""))
    desc = obj.get("objectDesc", {}).get("description") if isinstance(obj.get("objectDesc"), dict) else None
    title = desc or obj.get("description", obj.get("title", ""))
    contact = obj.get("contact", {}) if isinstance(obj.get("contact"), dict) else {}
    author = contact.get("nickname", obj.get("nickname", ""))

    media_list = obj.get("objectDesc", {}).get("media", []) if isinstance(obj.get("objectDesc"), dict) else []
    first_media = media_list[0] if isinstance(media_list, list) and media_list else {}

    create_time = int(obj.get("createtime", 0) or 0)
    publish_time = datetime.fromtimestamp(create_time).strftime("%Y-%m-%d %H:%M:%S") if create_time > 0 else ""

    return {
        "object_id": str(obj_id),
        "nonce_id": str(nonce_id),
        "title": str(title),
        "author": str(author),
        "author_id": str(contact.get("username", obj.get("username", ""))),
        "author_avatar": str(contact.get("headUrl", obj.get("headUrl", ""))),
        "author_auth": str(contact.get("authProfession", obj.get("authProfession", ""))),
        "author_signature": str(contact.get("signature", obj.get("signature", ""))),
        "create_time": create_time,
        "publish_time": publish_time,
        "like_count": int(obj.get("likeCount", 0) or 0),
        "forward_count": int(obj.get("forwardCount", 0) or 0),
        "fav_count": int(obj.get("favCount", 0) or 0),
        "comment_count": int(obj.get("commentCount", 0) or 0),
        "read_count": int(obj.get("readCount", 0) or 0),
        "duration_seconds": int(first_media.get("videoPlayLen", 0) or 0),
        "resolution": str(first_media.get("videoResolution", "")),
        "cover_url": str(first_media.get("thumbUrl", "")),
        "download_url": str(first_media.get("url", "")),
        "decode_key": str(first_media.get("decodeKey", "")),
        "file_size": int(first_media.get("fileSize", 0) or 0),
        "source_url": video_url
    }


def resolve_video_by_url(base_url: str, video_url: str) -> dict:
    """通过视频分享链接解析完整视频号详情"""
    print(f"[*] 正在解析视频链接并联调视频号详情: {video_url} ...")
    
    # 优先使用 /api/channels/feed/profile 接口
    try:
        profile_url = f"{base_url}/api/channels/feed/profile?url={urllib.parse.quote(video_url)}"
        resp = http_get(profile_url, timeout=30)
        if resp.get("code") == 0:
            data = resp.get("data", {})
            obj = data.get("object", data)
            details = _extract_video_details(obj, video_url)
            if details["object_id"]:
                print(f"[+] 视频号信息解析成功: 《{details['title'][:30] or '未命名视频'}》 | ID: {details['object_id']} | 作者: {details['author']}")
                return details
    except Exception as e:
        print(f"[-] /feed/profile 尝试解析失败: {e}，尝试 /share/resolve ...")

    # 备选使用 /api/channels/share/resolve 接口
    try:
        resolve_url = f"{base_url}/api/channels/share/resolve"
        resp = http_post(resolve_url, {"urls": [video_url]}, timeout=30)
        if resp.get("code") == 0:
            resolved_list = resp.get("data", {}).get("resolved", [])
            if resolved_list:
                item = resolved_list[0]
                obj_id = item.get("id", "")
                title = item.get("title", "")
                author = item.get("authorName", "")
                if obj_id:
                    print(f"[+] 视频批量解析成功: 《{title[:30]}》 | ID: {obj_id} | 作者: {author}")
                    return {
                        "object_id": obj_id,
                        "nonce_id": "",
                        "title": title,
                        "author": author,
                        "download_url": item.get("url", ""),
                        "decode_key": item.get("key", ""),
                        "cover_url": item.get("coverUrl", ""),
                        "resolution": item.get("resolution", ""),
                        "duration_seconds": int(round((item.get("durationMs", 0) or 0) / 1000)),
                        "source_url": video_url
                    }
    except Exception as e:
        print(f"[-] /share/resolve 尝试解析失败: {e}")

    raise RuntimeError(f"无法从链接解析出有效视频元数据: {video_url}")


def resolve_video_by_id(base_url: str, object_id: str, nonce_id: str = "") -> dict:
    """通过视频 ID 反查视频号详情与作者元数据"""
    print(f"[*] 正在通过视频 ID 联调采集视频号信息: {object_id} ...")
    try:
        profile_url = f"{base_url}/api/channels/feed/profile?object_id={urllib.parse.quote(object_id)}"
        if nonce_id:
            profile_url += f"&nonce_id={urllib.parse.quote(nonce_id)}"
        resp = http_get(profile_url, timeout=30)
        if resp.get("code") == 0:
            data = resp.get("data", {})
            obj = data.get("object", data)
            details = _extract_video_details(obj)
            if details["object_id"]:
                print(f"[+] 视频号信息反查成功: 《{details['title'][:30] or '未命名视频'}》 | ID: {details['object_id']} | 作者: {details['author']}")
                return details
    except Exception as e:
        print(f"[-] 视频号信息反查跳过: {e}")
    return {
        "object_id": object_id,
        "nonce_id": nonce_id,
        "title": f"video_{object_id[:16]}",
        "author": "author"
    }


# ---------------------------------------------------------
# 舆情与意图分类分析
# ---------------------------------------------------------
def clean_text(text: str) -> str:
    """去除换行、多余空格及特殊空白符号"""
    if not text:
        return ""
    text = text.replace("\r", " ").replace("\n", " ").strip()
    return re.sub(r"\s+", " ", text)


def classify_sentiment_and_intent(content: str) -> dict:
    """分析单条评论的意图、舆情倾向与购买意向"""
    cleaned = clean_text(content)
    if not cleaned:
        return {
            "sentiment": "中性互动",
            "intent": "日常闲聊/打卡",
            "has_purchase_intent": False,
            "matched_keywords": []
        }

    matched_intents = []
    matched_keywords = []

    for intent, patterns in INTENT_PATTERNS.items():
        for pat in patterns:
            if re.search(pat, cleaned, re.IGNORECASE):
                if intent not in matched_intents:
                    matched_intents.append(intent)
                matched_keywords.append(pat.replace(r"\b", ""))

    # 确定购买意向
    has_purchase = "购买/咨询意向" in matched_intents

    # 确定主意图
    if "购买/咨询意向" in matched_intents:
        primary_intent = "购买/咨询意向"
    elif "痛点/求助提问" in matched_intents:
        primary_intent = "痛点/求助提问"
    elif "避坑/负面质疑" in matched_intents:
        primary_intent = "避坑/负面质疑"
    elif "正向夸赞/认同" in matched_intents:
        primary_intent = "正向夸赞/认同"
    else:
        # 检测是否包含问号
        if any(q in cleaned for q in ["?", "？", "怎么", "为何", "求"]):
            primary_intent = "痛点/求助提问"
            matched_keywords.append("疑问句式")
        else:
            primary_intent = "日常闲聊/打卡"

    # 确定舆情情感倾向
    if primary_intent == "避坑/负面质疑":
        sentiment = "负面质疑/吐槽"
    elif primary_intent == "正向夸赞/认同":
        sentiment = "正向夸赞"
    elif primary_intent in ("购买/咨询意向", "痛点/求助提问"):
        sentiment = "疑问/痛点"
    else:
        sentiment = "中性互动"

    return {
        "sentiment": sentiment,
        "intent": primary_intent,
        "has_purchase_intent": has_purchase,
        "matched_keywords": list(set(matched_keywords))[:5]
    }


def extract_keywords(text: str) -> list:
    """简单中文热词粗提取 (2-4字有意义词汇)"""
    cleaned = re.sub(r"[^\u4e00-\u9fa5a-zA-Z0-9]", " ", text)
    tokens = []
    words = cleaned.split()
    for w in words:
        if len(w) >= 2 and w not in STOP_WORDS:
            tokens.append(w)
        # 针对长词做2-3字窗口滑动切分
        if len(w) >= 4:
            for i in range(len(w) - 1):
                sub = w[i:i+2]
                if sub not in STOP_WORDS:
                    tokens.append(sub)
    return tokens


# ---------------------------------------------------------
# 递归抓取评论区全量树形结构
# ---------------------------------------------------------
def format_timestamp(ts: int) -> str:
    if not ts:
        return ""
    try:
        return datetime.fromtimestamp(int(ts)).strftime("%Y-%m-%d %H:%M:%S")
    except Exception:
        return str(ts)


def extract_region(item: dict) -> str:
    region_info = item.get("ipRegionInfo", item.get("ip_region_info", {}))
    if isinstance(region_info, dict):
        return region_info.get("regionText", region_info.get("region_text", ""))
    return str(item.get("ipRegion", item.get("ip_region", "")))


def parse_comment_item(
    item: dict,
    level: int = 1,
    root_id: str = "",
    author_nickname: str = "",
    author_username: str = ""
) -> dict:
    comment_id = str(item.get("commentId", item.get("comment_id", "")))
    username = str(item.get("username", ""))
    nickname = str(item.get("nickname", "热心网友"))
    content = str(item.get("content", ""))
    createtime = int(item.get("createtime", item.get("createTime", 0)))
    publish_time = format_timestamp(createtime)
    like_count = int(item.get("likeCount", item.get("like_count", 0)))
    like_flag = int(item.get("likeFlag", item.get("like_flag", 0)))
    expand_count = int(item.get("expandCommentCount", item.get("expand_comment_count", 0)))
    reply_comment_id = str(item.get("replyCommentId", item.get("reply_comment_id", "")))
    reply_content = str(item.get("replyContent", item.get("reply_content", "")))
    head_url = str(item.get("headUrl", item.get("head_url", "")))
    region = extract_region(item)
    continue_flag = int(item.get("continueFlag", item.get("continue_flag", 0)))
    display_flag = int(item.get("displayFlag", item.get("display_flag", 0)))
    ext_flag = int(item.get("extFlag", item.get("ext_flag", 0)))

    # 互动与身份特征提取
    # 1. 置顶标记 (displayFlag 位 0 为 1 表示作者置顶评论)
    is_pinned = bool(display_flag & 1)
    
    # 2. 作者点赞标记 (extFlag / displayFlag 相关标志位)
    is_author_liked = bool((ext_flag & 1) or (ext_flag & 2) or (display_flag & 2))

    # 3. 作者亲自回复标记 (比对评论者昵称或 username 是否与视频创作者相同)
    is_author_reply = bool(
        (author_nickname and nickname == author_nickname) or
        (author_username and username == author_username)
    )

    # 4. 评论者是否开通视频号 (视频号博主唯一 ID 以 v2_ 或 v1_ 开头，可直接抓取其主页)
    is_finder_account = bool(username.startswith("v2_") or username.startswith("v1_"))

    analysis = classify_sentiment_and_intent(content)

    res = {
        "level": level,
        "comment_id": comment_id,
        "root_comment_id": root_id or (comment_id if level == 1 else ""),
        "reply_comment_id": reply_comment_id,
        "reply_content": clean_text(reply_content),
        "username": username,
        "nickname": nickname,
        "head_url": head_url,
        "content": clean_text(content),
        "create_time": createtime,
        "publish_time": publish_time,
        "like_count": like_count,
        "like_flag": like_flag,
        "expand_comment_count": expand_count,
        "region": region,
        "continue_flag": continue_flag,
        "display_flag": display_flag,
        "ext_flag": ext_flag,
        "is_pinned": is_pinned,
        "is_author_liked": is_author_liked,
        "is_author_reply": is_author_reply,
        "is_finder_account": is_finder_account,
        "sentiment": analysis["sentiment"],
        "intent": analysis["intent"],
        "has_purchase_intent": analysis["has_purchase_intent"],
        "keywords": analysis["matched_keywords"],
        "replies": []
    }
    return res


def crawl_comments_direct(
    base_url: str,
    object_id: str,
    nonce_id: str,
    author_nickname: str = "",
    author_username: str = "",
    delay: float = 0.3,
    max_pages: int = 0
) -> list:
    """直接通过 /api/channels/feed/comment/list 分页递归抓取一级与二级评论"""
    list_url = f"{base_url}/api/channels/feed/comment/list"
    print(f"[*] 开始递归抓取评论区数据 (视频 ID: {object_id}) ...")
    effective_nonce_id = nonce_id or "_0_0_0_0"
    
    root_comments = []
    seen_root_ids = set()
    next_marker = ""
    page = 1

    # 1. 抓取所有一级根评论
    while True:
        payload = {
            "object_id": object_id,
            "nonce_id": effective_nonce_id,
            "comment_id": "",
            "next_marker": next_marker
        }
        print(f"    [-] 正在获取第 {page} 页一级根评论 ...", end="", flush=True)
        try:
            resp = http_post(list_url, payload)
        except Exception as e:
            print(f" 失败: {e}")
            break

        # 兼容不同包装层级
        data = resp.get("data", {})
        if "data" in data and isinstance(data["data"], dict):
            data = data["data"]

        items = data.get("commentInfo", [])
        last_buffer = data.get("lastBuffer", "")
        new_count = 0

        for it in items:
            cid = str(it.get("commentId", ""))
            if not cid or cid in seen_root_ids:
                continue
            seen_root_ids.add(cid)
            root_obj = parse_comment_item(it, level=1, author_nickname=author_nickname, author_username=author_username)
            
            # 检查自带的 levelTwoComment 初始二级回复
            inline_replies = it.get("levelTwoComment", [])
            if inline_replies and isinstance(inline_replies, list):
                for sub in inline_replies:
                    sub_obj = parse_comment_item(sub, level=2, root_id=cid, author_nickname=author_nickname, author_username=author_username)
                    root_obj["replies"].append(sub_obj)
            
            root_comments.append(root_obj)
            new_count += 1

        print(f" 本页新增 {new_count} 条 (累计一级根评: {len(root_comments)} 条)")

        if not last_buffer or new_count == 0:
            print(f"[*] 一级根评论抓取完毕，共计 {len(root_comments)} 条。")
            break

        if max_pages > 0 and page >= max_pages:
            print(f"[*] 已达到设置的最大页数限制 ({max_pages} 页)，停止抓取根评论。")
            break

        next_marker = last_buffer
        page += 1
        time.sleep(delay)

    # 2. 针对有子回复的根评论，递归抓取全量二级回复
    reply_targets = [c for c in root_comments if c["expand_comment_count"] > len(c["replies"]) or c["continue_flag"] > 0]
    print(f"[*] 发现 {len(reply_targets)} 条一级评论含有二级回复，开始递归抓取二级回复...")

    total_replies_count = sum(len(c["replies"]) for c in root_comments)
    for idx, parent in enumerate(reply_targets, start=1):
        parent_id = parent["comment_id"]
        seen_reply_ids = {r["comment_id"] for r in parent["replies"]}
        reply_marker = ""
        reply_page = 1

        print(f"    [{idx}/{len(reply_targets)}] 抓取评论 [{parent['nickname']}] 的二级回复 (预期: {parent['expand_comment_count']} 条)...", end="", flush=True)
        sub_added = 0

        while True:
            sub_payload = {
                "object_id": object_id,
                "nonce_id": "",
                "comment_id": parent_id,
                "next_marker": reply_marker
            }
            try:
                sub_resp = http_post(list_url, sub_payload)
            except Exception as e:
                print(f" 失败: {e}", end="")
                break

            sub_data = sub_resp.get("data", {})
            if "data" in sub_data and isinstance(sub_data["data"], dict):
                sub_data = sub_data["data"]

            sub_items = sub_data.get("commentInfo", [])
            sub_last_buffer = sub_data.get("lastBuffer", "")
            page_sub_added = 0

            for sub_it in sub_items:
                scid = str(sub_it.get("commentId", ""))
                if not scid or scid in seen_reply_ids:
                    continue
                seen_reply_ids.add(scid)
                reply_obj = parse_comment_item(sub_it, level=2, root_id=parent_id, author_nickname=author_nickname, author_username=author_username)
                parent["replies"].append(reply_obj)
                page_sub_added += 1
                sub_added += 1

            if not sub_last_buffer or page_sub_added == 0:
                break
            
            reply_marker = sub_last_buffer
            reply_page += 1
            time.sleep(delay)

        total_replies_count += sub_added
        print(f" 获取到 {len(parent['replies'])} 条二级回复")

    print(f"[+] 树形评论区抓取完成！根评论: {len(root_comments)} 条，二级回复: {total_replies_count} 条，总计: {len(root_comments) + total_replies_count} 条。")
    return root_comments


def crawl_comments_via_job(
    base_url: str,
    object_id: str,
    nonce_id: str,
    title: str = "",
    author: str = ""
) -> list:
    """通过服务端的后台导出任务 (/api/channels/feed/comment/export) 抓取评论数据"""
    export_url = f"{base_url}/api/channels/feed/comment/export"
    status_url = f"{base_url}/api/channels/feed/comment/export/status"
    
    print(f"[*] 提交服务端评论导出任务 (ID: {object_id}) ...")
    payload = {
        "object_id": object_id,
        "nonce_id": nonce_id,
        "title": title,
        "author": author
    }
    resp = http_post(export_url, payload)
    if resp.get("code") != 0 and resp.get("code") != 200:
        raise RuntimeError(f"提交导出任务失败: {resp.get('message', '未知错误')}")

    job_data = resp.get("data", {})
    job_id = job_data.get("job_id", "")
    print(f"[+] 导出任务已接收，任务 ID: {job_id}，正在轮询等待完成...")

    while True:
        time.sleep(1.0)
        s_resp = http_get(f"{status_url}?job_id={job_id}")
        s_data = s_resp.get("data", {})
        status = s_data.get("status", "")
        progress = s_data.get("progress", {})
        stage = progress.get("stage", "running")
        top_count = progress.get("top_level_count", 0)
        reply_count = progress.get("reply_count", 0)

        print(f"\r    [-] 阶段: {stage} | 一级评论: {top_count} | 二级回复: {reply_count} ...", end="", flush=True)

        if status == "succeeded":
            print("\n[+] 服务端导出任务已成功完成！")
            result = s_data.get("result", {})
            saved_path = result.get("saved_path", "")
            if saved_path and os.path.exists(saved_path):
                print(f"[*] 读取服务端生成的数据文件: {saved_path}")
                with open(saved_path, "r", encoding="utf-8") as f:
                    file_content = json.load(f)
                raw_info = file_content.get("commentInfo", [])
                root_comments = []
                for it in raw_info:
                    root_obj = parse_comment_item(it, level=1)
                    sub_list = it.get("levelTwoComment", [])
                    if sub_list:
                        for sub in sub_list:
                            root_obj["replies"].append(parse_comment_item(sub, level=2, root_id=root_obj["comment_id"]))
                    root_comments.append(root_obj)
                return root_comments
            break
        elif status == "failed":
            err_msg = s_data.get("error", "未知错误")
            raise RuntimeError(f"服务端评论导出失败: {err_msg}")

    raise RuntimeError("未能从服务端导出任务获取到数据文件")


# ---------------------------------------------------------
# 数据聚合与舆情受众分析报告生成
# ---------------------------------------------------------
def flatten_comments(root_comments: list) -> list:
    """将树形结构展开为一维列表"""
    flat = []
    for root in root_comments:
        flat.append(root)
        for rep in root.get("replies", []):
            flat.append(rep)
    return flat


def analyze_comment_corpus(root_comments: list, video_info: dict) -> dict:
    """全面聚合与分析评论区舆情及受众画像"""
    flat_comments = flatten_comments(root_comments)
    total_comments = len(flat_comments)
    root_count = len(root_comments)
    reply_count = total_comments - root_count

    # 1. 获赞与互动指标
    total_likes = sum(c["like_count"] for c in flat_comments)
    max_likes = max((c["like_count"] for c in flat_comments), default=0)
    avg_likes = round(total_likes / total_comments, 2) if total_comments > 0 else 0
    reply_ratio = round(reply_count / root_count, 2) if root_count > 0 else 0

    # 2. 互动与账号特征统计
    pinned_count = sum(1 for c in flat_comments if c.get("is_pinned"))
    author_liked_count = sum(1 for c in flat_comments if c.get("is_author_liked"))
    author_reply_count = sum(1 for c in flat_comments if c.get("is_author_reply"))
    finder_account_count = sum(1 for c in flat_comments if c.get("is_finder_account"))

    # 3. 舆情分布与意图统计
    sentiment_counter = Counter(c["sentiment"] for c in flat_comments)
    intent_counter = Counter(c["intent"] for c in flat_comments)
    purchase_leads = [c for c in flat_comments if c["has_purchase_intent"]]

    sentiment_stats = {
        "正向夸赞": sentiment_counter.get("正向夸赞", 0),
        "疑问/痛点": sentiment_counter.get("疑问/痛点", 0),
        "负面质疑/吐槽": sentiment_counter.get("负面质疑/吐槽", 0),
        "中性互动": sentiment_counter.get("中性互动", 0),
    }

    sentiment_pct = {}
    for k, v in sentiment_stats.items():
        sentiment_pct[k] = f"{round((v / total_comments * 100), 1)}%" if total_comments > 0 else "0%"

    # 4. 爆款神评榜 Top 10
    top_liked = sorted(flat_comments, key=lambda x: x["like_count"], reverse=True)[:10]

    # 5. 高价值购买意向精选 Top 10
    top_purchase = sorted(purchase_leads, key=lambda x: x["like_count"], reverse=True)[:10]

    # 6. 受众 IP 地域分布 Top 10
    regions = [c["region"] for c in flat_comments if c["region"]]
    region_counter = Counter(regions)
    top_regions = region_counter.most_common(10)

    # 7. 活跃发评受众 Top 10
    user_counter = Counter((c["nickname"], c["username"]) for c in flat_comments if c["username"])
    top_users = [
        {"nickname": k[0], "username": k[1], "count": v}
        for k, v in user_counter.most_common(10)
    ]

    # 8. 核心词频统计 (Top 20)
    all_words = []
    for c in flat_comments:
        all_words.extend(extract_keywords(c["content"]))
    word_counter = Counter(all_words)
    top_keywords = word_counter.most_common(20)

    return {
        "video_info": video_info,
        "summary": {
            "total_comments": total_comments,
            "root_comments_count": root_count,
            "replies_count": reply_count,
            "reply_ratio": reply_ratio,
            "total_likes": total_likes,
            "max_likes": max_likes,
            "avg_likes": avg_likes,
            "pinned_count": pinned_count,
            "author_liked_count": author_liked_count,
            "author_reply_count": author_reply_count,
            "finder_account_count": finder_account_count,
            "purchase_leads_count": len(purchase_leads),
            "purchase_leads_pct": f"{round((len(purchase_leads) / total_comments * 100), 1)}%" if total_comments > 0 else "0%",
        },
        "sentiment_stats": sentiment_stats,
        "sentiment_percentages": sentiment_pct,
        "intent_distribution": dict(intent_counter),
        "top_liked_comments": top_liked,
        "top_purchase_leads": top_purchase,
        "top_regions": [{"region": r[0], "count": r[1]} for r in top_regions],
        "top_users": top_users,
        "top_keywords": [{"keyword": w[0], "count": w[1]} for w in top_keywords],
        "generated_at": datetime.now().strftime("%Y-%m-%d %H:%M:%S")
    }


def format_report_text(analysis: dict) -> str:
    """生成格式化 ASCII 文本舆情与受众分析报告"""
    info = analysis["video_info"]
    s = analysis["summary"]
    sent = analysis["sentiment_stats"]
    pct = analysis["sentiment_percentages"]
    
    lines = []
    lines.append("=" * 72)
    lines.append("           微信视频号 - 评论区舆情与受众画像分析报告")
    lines.append("=" * 72)
    lines.append(f"视频标题: {info.get('title') or '未命名'}")
    author_str = info.get('author') or '未知'
    extra_auth = []
    if info.get('author_auth'):
        extra_auth.append(f"认证: {info['author_auth']}")
    if info.get('author_id'):
        extra_auth.append(f"ID: {info['author_id']}")
    if extra_auth:
        author_str += f" ({' | '.join(extra_auth)})"
    lines.append(f"视频作者: {author_str}")
    lines.append(f"视频 ID : {info.get('object_id', '')}")
    if info.get('publish_time'):
        lines.append(f"发布时间: {info['publish_time']} | 时长: {info.get('duration_seconds', 0)}秒 | 分辨率: {info.get('resolution', '')}")
    if info.get('like_count') or info.get('forward_count') or info.get('fav_count') or info.get('comment_count'):
        lines.append(f"官方大盘: {info.get('like_count', 0)} 点赞 | {info.get('forward_count', 0)} 转发 | {info.get('fav_count', 0)} 收藏 | {info.get('comment_count', 0)} 评论")
    lines.append(f"分析时间: {analysis['generated_at']}")
    lines.append("-" * 72)
    lines.append("【一、 互动大盘总览】")
    lines.append(f"  • 评论总数: {s['total_comments']} 条 (一级根评: {s['root_comments_count']} 条 | 二级回复: {s['replies_count']} 条)")
    lines.append(f"  • 裂变讨论度 (二开率): {s['reply_ratio']} (每条根评平均产生 {s['reply_ratio']} 条二级互动)")
    lines.append(f"  • 点赞总数: {s['total_likes']} 赞 | 单条最高赞: {s['max_likes']} 赞 | 平均获赞: {s['avg_likes']} 赞")
    lines.append(f"  • 高价值转化潜质: {s['purchase_leads_count']} 条潜在购买/咨询 (占比 {s['purchase_leads_pct']})")
    lines.append("-" * 72)
    lines.append("【二、 互动标识与受众博主画像】")
    lines.append(f"  • 作者互动标记: 作者点赞 {s['author_liked_count']} 条 | 作者置顶 {s['pinned_count']} 条 | 作者回复 {s['author_reply_count']} 条")
    finder_pct = f"{round((s['finder_account_count'] / s['total_comments'] * 100), 1)}%" if s['total_comments'] > 0 else "0%"
    lines.append(f"  • 视频号博主受众: {s['finder_account_count']} 条评论由已开通视频号的创作者发布 (占比 {finder_pct})")
    lines.append("-" * 72)
    lines.append("【三、 舆情情感与受众意图倾向】")
    lines.append(f"  • 正向夸赞/认可: {sent['正向夸赞']} 条 ({pct['正向夸赞']})")
    lines.append(f"  • 疑问/求助痛点: {sent['疑问/痛点']} 条 ({pct['疑问/痛点']})")
    lines.append(f"  • 负面质疑/吐槽: {sent['负面质疑/吐槽']} 条 ({pct['负面质疑/吐槽']})")
    lines.append(f"  • 中性日常互动 : {sent['中性互动']} 条 ({pct['中性互动']})")
    lines.append("-" * 72)
    lines.append("【四、 核心受众地域分布 (Top 10)】")
    if analysis["top_regions"]:
        for idx, r in enumerate(analysis["top_regions"], start=1):
            lines.append(f"  [{idx:2d}] {r['region'] or '未知'}: {r['count']} 条")
    else:
        lines.append("  (暂无地域数据)")
    lines.append("-" * 72)
    lines.append("【五、 评论区高频热词与关注焦点 (Top 20)】")
    kw_str = " | ".join([f"{item['keyword']}({item['count']})" for item in analysis["top_keywords"][:10]])
    kw_str2 = " | ".join([f"{item['keyword']}({item['count']})" for item in analysis["top_keywords"][10:20]])
    lines.append(f"  {kw_str}")
    if kw_str2:
        lines.append(f"  {kw_str2}")
    lines.append("-" * 72)
    lines.append("【六、 爆款神评排行 Top 5】")
    for idx, c in enumerate(analysis["top_liked_comments"][:5], start=1):
        level_str = "一级" if c["level"] == 1 else "二级"
        pinned_tag = "[置顶] " if c.get("is_pinned") else ""
        liked_tag = "[作者赞过] " if c.get("is_author_liked") else ""
        lines.append(f"  [{idx}] {pinned_tag}{liked_tag}【{c['like_count']}赞】 {c['nickname']} ({level_str} | {c['region'] or '未知'}):")
        lines.append(f"      “{c['content']}”")
    lines.append("-" * 72)
    lines.append("【七、 高价值带货与转化意向精选 Top 5 (咨询/求购/求链接)】")
    if analysis["top_purchase_leads"]:
        for idx, c in enumerate(analysis["top_purchase_leads"][:5], start=1):
            lines.append(f"  [{idx}] {c['nickname']} ({c['publish_time']}) 标签: {c['intent']}:")
            lines.append(f"      “{c['content']}”")
    else:
        lines.append("  (评论区暂未检测到明显求购/询价关键词)")
    lines.append("=" * 72)
    return "\n".join(lines)


# ---------------------------------------------------------
# 数据导出
# ---------------------------------------------------------
def clean_filename(s: str) -> str:
    return re.sub(r'[\\/*?:"<>|]', "", s).strip().replace(" ", "_")


def export_files(
    root_comments: list,
    analysis: dict,
    video_info: dict,
    output_dir: str,
    export_format: str = "all"
):
    Path(output_dir).mkdir(parents=True, exist_ok=True)
    title = clean_filename(video_info.get("title", "")) or "video"
    obj_id = clean_filename(video_info.get("object_id", ""))[:16]
    prefix = f"{title}_{obj_id}" if obj_id else title

    created_files = []

    # 1. 导出树形拓扑 JSON
    if export_format in ("all", "json"):
        json_path = os.path.join(output_dir, f"{prefix}_comments_tree.json")
        tree_payload = {
            "video_info": video_info,
            "summary": analysis["summary"],
            "comment_tree": root_comments
        }
        with open(json_path, "w", encoding="utf-8") as f:
            json.dump(tree_payload, f, ensure_ascii=False, indent=2)
        created_files.append(("树形 JSON", json_path))

    # 2. 导出扁平表格 CSV (带 UTF-8 BOM 兼容 Excel)
    if export_format in ("all", "csv"):
        csv_path = os.path.join(output_dir, f"{prefix}_comments.csv")
        flat_list = flatten_comments(root_comments)
        
        headers = [
            "层级", "评论ID", "根评论ID", "回复目标ID", "被回复内容摘要",
            "评论者昵称", "评论者用户ID", "评论者头像", "是否开通视频号", "IP属地", "评论内容",
            "点赞数", "是否置顶", "作者是否赞过", "是否作者亲自回复", "二级回复数",
            "发布时间", "舆情情感倾向", "用户意图", "是否含购买意向", "提取关键词"
        ]

        with open(csv_path, "w", encoding="utf-8-sig", newline="") as f:
            writer = csv.writer(f)
            writer.writerow(headers)
            for c in flat_list:
                writer.writerow([
                    "一级评论" if c["level"] == 1 else "二级回复",
                    c["comment_id"],
                    c["root_comment_id"],
                    c["reply_comment_id"],
                    c["reply_content"],
                    c["nickname"],
                    c["username"],
                    c.get("head_url", ""),
                    "是" if c.get("is_finder_account") else "否",
                    c["region"],
                    c["content"],
                    c["like_count"],
                    "是" if c.get("is_pinned") else "否",
                    "是" if c.get("is_author_liked") else "否",
                    "是" if c.get("is_author_reply") else "否",
                    c["expand_comment_count"] if c["level"] == 1 else 0,
                    c["publish_time"],
                    c["sentiment"],
                    c["intent"],
                    "是" if c["has_purchase_intent"] else "否",
                    "; ".join(c.get("keywords", []))
                ])
        created_files.append(("Excel CSV (UTF-8 BOM)", csv_path))

    # 3. 导出舆情受众分析报告
    if export_format in ("all", "report", "json"):
        analysis_json_path = os.path.join(output_dir, f"{prefix}_analysis.json")
        with open(analysis_json_path, "w", encoding="utf-8") as f:
            json.dump(analysis, f, ensure_ascii=False, indent=2)
        created_files.append(("舆情分析 JSON", analysis_json_path))

        report_txt_path = os.path.join(output_dir, f"{prefix}_report.txt")
        report_text = format_report_text(analysis)
        with open(report_txt_path, "w", encoding="utf-8") as f:
            f.write(report_text)
        created_files.append(("舆情受众报告 TXT", report_txt_path))

    print("\n[+] 导出完成！已生成以下数据文件:")
    for label, path in created_files:
        size_kb = round(os.path.getsize(path) / 1024, 2)
        print(f"    • {label:20s}: {path} ({size_kb} KB)")


# ---------------------------------------------------------
# 主程序入口
# ---------------------------------------------------------
def main():
    parser = argparse.ArgumentParser(
        description="微信视频号 - 评论区全量树形结构抓取与舆情受众数据分析工具"
    )
    parser.add_argument("-o", "--object-id", default="", help="视频 object_id (如 export_xxx 或 纯数字ID)")
    parser.add_argument("-n", "--nonce-id", default="", help="视频 object_nonce_id (抓取一级评论必填，可通过分享链接自动解析)")
    parser.add_argument("-u", "--url", default="", help="视频分享链接 (如 https://weixin.qq.com/sph/xxx，自动解析 ID 与 Nonce)")
    parser.add_argument("-l", "--latest", action="store_true", help="自动抓取微信客户端最近一次打开浏览的视频")
    parser.add_argument("-t", "--title", default="", help="视频标题 (可选，用于文件命名)")
    parser.add_argument("-a", "--author", default="", help="视频作者昵称 (可选)")
    parser.add_argument("--api-base", default="http://127.0.0.1:2026", help="wx_channel 服务地址 (默认: http://127.0.0.1:2026)")
    parser.add_argument("--output-dir", default="downloads/comments", help="输出文件夹路径 (默认: downloads/comments)")
    parser.add_argument("--mode", choices=["auto", "direct", "job"], default="auto", help="抓取模式: direct=直接分页递归, job=服务端异步导出任务, auto=优先直接抓取")
    parser.add_argument("--delay", type=float, default=0.3, help="分页抓取间隔秒数 (默认: 0.3s)")
    parser.add_argument("--max-pages", type=int, default=0, help="最多抓取一级评论页数 (0 为不限制抓取全量)")
    parser.add_argument("--format", choices=["all", "json", "csv", "report"], default="all", help="导出格式: all, json, csv, report")

    args = parser.parse_args()

    if not args.object_id and not args.url and not args.latest:
        parser.print_help()
        print("\n[-] 错误: 请至少提供 --object-id、--url 或 --latest 其中之一！")
        print("    提示: 若持有短链 (https://weixin.qq.com/sph/xxx)，只需在微信中发给「文件传输助手」并点击打开，")
        print("          然后直接运行: python scripts/crawl_comments.py --latest 即可一键自动捕获并分析！")
        sys.exit(1)

    print("=" * 72)
    print("      微信视频号 - 评论区全量树形抓取 & 舆情受众数据分析")
    print("=" * 72)

    # 1. 检查本地服务状态
    check_status(args.api_base)

    # 2. 解析视频信息
    object_id = args.object_id.strip()
    nonce_id = args.nonce_id.strip()
    title = args.title.strip()
    author = args.author.strip()

    if args.latest:
        video_info = resolve_video_latest(args.api_base)
        if not object_id:
            object_id = video_info["object_id"]
        if not nonce_id:
            nonce_id = video_info["nonce_id"]
        if not title:
            title = video_info["title"]
        if not author:
            author = video_info["author"]
    elif args.url:
        try:
            video_info = resolve_video_by_url(args.api_base, args.url.strip())
        except Exception as e:
            print(f"[-] {e}")
            print("[!] 提示: 微信短链 (sph/xxx) 需在微信端内打开。")
            print("    请在微信中将该链接发送至「文件传输助手」并点击打开该视频，系统将自动捕获！")
            print("    打开后，可直接运行: python scripts/crawl_comments.py --latest 即可一键全量采集！")
            sys.exit(1)
        if not object_id:
            object_id = video_info["object_id"]
        if not nonce_id:
            nonce_id = video_info["nonce_id"]
        if not title:
            title = video_info["title"]
        if not author:
            author = video_info["author"]
    else:
        video_info = resolve_video_by_id(args.api_base, object_id, nonce_id)
        if not title and video_info.get("title"):
            title = video_info["title"]
        if not author and video_info.get("author"):
            author = video_info["author"]
        if not nonce_id and video_info.get("nonce_id"):
            nonce_id = video_info["nonce_id"]

    if not nonce_id and args.mode != "job":
        print("[!] 警告: 未提供 nonce_id，直接抓取一级根评论需要 nonce_id。")
        print("    如果直接抓取受阻，将自动尝试服务端 job 模式。")

    # 3. 执行抓取
    root_comments = []
    if args.mode == "job":
        root_comments = crawl_comments_via_job(args.api_base, object_id, nonce_id, title, author)
    else:
        try:
            root_comments = crawl_comments_direct(
                args.api_base, object_id, nonce_id, delay=args.delay, max_pages=args.max_pages
            )
        except Exception as e:
            if args.mode == "auto":
                print(f"[!] 直接抓取遇到问题 ({e})，正在自动切换为服务端 job 导出模式...")
                root_comments = crawl_comments_via_job(args.api_base, object_id, nonce_id, title, author)
            else:
                raise e

    if not root_comments:
        print("[!] 未抓取到任何评论数据（可能视频无评论，或已被设为私密）。")
        sys.exit(0)

    # 4. 舆情与受众画像深度分析
    print("\n[*] 正在运行舆情与受众分析引擎...")
    analysis = analyze_comment_corpus(root_comments, video_info)

    # 5. 打印终端分析报告
    report_text = format_report_text(analysis)
    print("\n" + report_text)

    # 6. 导出文件
    export_files(root_comments, analysis, video_info, args.output_dir, args.format)
    print("\n[✓] 全部流程执行成功！")


if __name__ == "__main__":
    main()
