#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
微信视频号 - 作者主页数据爬取与导出工具
支持通过作者昵称搜索或直接提供 username，自动化分页爬取作者主页全部视频、
互动数据（点赞/评论/收藏/转发）、视频下载直链与解密 Key、BGM、公众号图文文章及话题标签。
结果自动导出为结构化 JSON 与 Excel 兼容的 UTF-8 BOM CSV 文件。
"""

import sys
import os
import json
import csv
import time
import argparse
import urllib.request
import urllib.parse
import urllib.error
from datetime import datetime
from pathlib import Path


def http_get(url: str, timeout: int = 60) -> dict:
    req = urllib.request.Request(
        url,
        headers={
            "User-Agent": "wx-channel-crawler/1.0",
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


def check_status(base_url: str):
    """检查 wx_channel 本地服务及客户端就绪状态"""
    status_url = f"{base_url}/api/channels/status"
    try:
        data = http_get(status_url, timeout=5)
    except Exception as e:
        print(f"[!] 无法连接到本地 wx_channel 服务: {e}")
        print(f"    请确认 wx_channel.exe 是否已启动，且 API 端口为 2026")
        sys.exit(1)

    clients = data.get("clients", [])
    ready_clients = [c for c in clients if c.get("api_ready")]
    print(f"[*] wx_channel 服务正常运行 | 在线客户端: {len(clients)} (API 就绪: {len(ready_clients)})")
    if not ready_clients:
        print("[!] 警告: 当前没有 API 就绪的微信视频号客户端。")
        print("    请在微信中打开视频号（或通过 LiteApp 进入任意页面），以使 RPC 注入管道激活。")


def search_author(base_url: str, keyword: str) -> dict:
    """搜索作者账号，返回目标作者对象"""
    url = f"{base_url}/api/channels/contact/search?keyword={urllib.parse.quote(keyword)}"
    print(f"[*] 正在搜索作者: {keyword} ...")
    resp = http_get(url)
    
    if resp.get("code") != 0 and resp.get("code") != 200:
        raise RuntimeError(f"搜索作者失败: {resp.get('message', '未知错误')}")
    
    data = resp.get("data", {})
    info_list = data.get("infoList", [])
    if not info_list:
        raise RuntimeError(f"未找到与 '{keyword}' 相关的作者账号，请更换关键词重试。")
    
    print(f"[+] 找到 {len(info_list)} 个相关作者账号:")
    candidates = []
    for idx, item in enumerate(info_list):
        contact = item.get("contact", item)
        nickname = contact.get("nickname", "未命名")
        username = contact.get("username", "")
        signature = contact.get("signature", "").replace("\n", " ")
        auth_info = contact.get("authProfession", contact.get("authInfo", ""))
        print(f"    [{idx + 1}] {nickname} (ID: {username[:16]}...) | 认证: {auth_info or '无'} | 简介: {signature[:30]}")
        candidates.append({
            "nickname": nickname,
            "username": username,
            "avatar": contact.get("headUrl", contact.get("avatar", "")),
            "signature": signature,
            "auth_info": auth_info,
        })
    
    # 默认匹配第一个（最相关）
    selected = candidates[0]
    print(f"[*] 默认选择首选账号: {selected['nickname']} ({selected['username']})")
    return selected


def parse_video_item(raw_video: dict) -> dict:
    """提取单个视频的完整元数据"""
    contact = raw_video.get("contact", {})
    desc = raw_video.get("objectDesc", {})
    media_list = desc.get("media", [])
    media = media_list[0] if media_list else {}

    # 视频播放直链与解密 Key
    video_url = media.get("url", "")
    token = media.get("urlToken", media.get("url_token", ""))
    if video_url and token:
        separator = "&" if "?" in video_url else "?"
        video_url = f"{video_url}{separator}token={token}"
    decode_key = str(media.get("decodeKey", media.get("decode_key", "")))

    # 时长与分辨率
    duration_sec = media.get("videoPlayLen", media.get("video_play_len", 0))
    specs = media.get("spec", [])
    duration_ms = duration_sec * 1000
    if specs and isinstance(specs, list):
        first_spec = specs[0]
        if isinstance(first_spec, dict) and first_spec.get("durationMs"):
            duration_ms = first_spec["durationMs"]
    
    width = media.get("width", 0)
    height = media.get("height", 0)
    resolution = f"{width}x{height}" if width and height else media.get("videoResolution", "")

    # 发布时间
    create_time_sec = raw_video.get("createtime", raw_video.get("createTime", 0))
    publish_time = ""
    if create_time_sec:
        publish_time = datetime.fromtimestamp(create_time_sec).strftime("%Y-%m-%d %H:%M:%S")

    # 扩展图文（公众号文章）
    ext_reading = desc.get("extReading", desc.get("ext_reading", {}))
    ext_title = ext_reading.get("title", "")
    ext_url = ext_reading.get("url", "")

    # 背景音乐 (BGM)
    audio_info = desc.get("audioInfo", desc.get("audio_info", {}))
    music_name = audio_info.get("songName", audio_info.get("name", audio_info.get("title", "")))
    music_singer = audio_info.get("author", audio_info.get("singer", ""))
    music_url = audio_info.get("audioUrl", audio_info.get("url", ""))

    # 话题标签
    topics = []
    raw_topics = desc.get("topic", desc.get("topics", []))
    if isinstance(raw_topics, list):
        for t in raw_topics:
            if isinstance(t, dict):
                name = t.get("topic", t.get("name", t.get("title", "")))
                if name:
                    topics.append(name)
            elif isinstance(t, str) and t:
                topics.append(t)

    return {
        "id": str(raw_video.get("id", raw_video.get("objectId", ""))),
        "nonce_id": str(raw_video.get("objectNonceId", raw_video.get("nonceId", ""))),
        "title": desc.get("description", "").strip(),
        "author": contact.get("nickname", raw_video.get("nickname", "")),
        "author_id": contact.get("username", raw_video.get("username", "")),
        "publish_time": publish_time,
        "duration_seconds": round(duration_ms / 1000.0, 2),
        "resolution": resolution,
        "file_size": media.get("fileSize", media.get("file_size", 0)),
        "cover_url": media.get("thumbUrl", media.get("coverUrl", "")),
        "video_url": video_url,
        "decrypt_key": decode_key,
        "like_count": raw_video.get("likeCount", raw_video.get("like_count", 0)),
        "comment_count": raw_video.get("commentCount", raw_video.get("comment_count", 0)),
        "fav_count": raw_video.get("favCount", raw_video.get("fav_count", 0)),
        "forward_count": raw_video.get("forwardCount", raw_video.get("forward_count", 0)),
        "music_name": music_name,
        "music_singer": music_singer,
        "music_url": music_url,
        "ext_reading_title": ext_title,
        "ext_reading_url": ext_url,
        "topics": topics,
    }


def crawl_author_feeds(base_url: str, username: str, author_info: dict, max_pages: int = 0) -> list:
    """全量分页爬取作者主页视频"""
    next_marker = ""
    page = 1
    all_videos = []
    seen_ids = set()

    print(f"[*] 开始爬取作者视频列表 (username: {username}) ...")
    while True:
        url = f"{base_url}/api/channels/contact/feed/list?username={urllib.parse.quote(username)}"
        if next_marker:
            url += f"&next_marker={urllib.parse.quote(next_marker)}"

        print(f"    [-] 正在获取第 {page} 页数据 ...")
        resp = http_get(url)
        if resp.get("code") != 0 and resp.get("code") != 200:
            print(f"[!] 第 {page} 页获取失败: {resp.get('message', '未知错误')}")
            break

        data = resp.get("data", {})
        # 兼容不同版本字段结构
        raw_items = data.get("object", data.get("objectList", []))
        if not raw_items and isinstance(data, list):
            raw_items = data

        page_count = 0
        for item in raw_items:
            if not isinstance(item, dict):
                continue
            video = parse_video_item(item)
            if video["id"] and video["id"] not in seen_ids:
                seen_ids.add(video["id"])
                all_videos.append(video)
                page_count += 1

        print(f"    [+] 第 {page} 页解析成功: 新增 {page_count} 条视频 (累计: {len(all_videos)} 条)")

        # 游标更新与分页判断
        next_marker = data.get("lastBuffer", data.get("lastBuff", ""))
        continue_flag = data.get("continueFlag", 1)

        # 终止条件：没有新数据、continueFlag == 0、游标为空、或达到最大页限制
        if not raw_items or not next_marker or continue_flag == 0:
            print("[*] 已到达最后一页，爬取完成。")
            break

        if max_pages and page >= max_pages:
            print(f"[*] 已达到设置的最大爬取页数限制 ({max_pages} 页)，停止爬取。")
            break

        page += 1
        time.sleep(0.8)  # 礼貌间隔，避免频繁 RPC 触发客户端风控

    return all_videos


def export_results(output_dir: Path, author_info: dict, videos: list, export_format: str):
    """导出结果为 JSON 和 CSV"""
    output_dir.mkdir(parents=True, exist_ok=True)
    clean_name = "".join(c for c in author_info.get("nickname", "author") if c.isalnum() or c in (" ", "_", "-")).strip() or "author"
    safe_uid = author_info.get("username", "")[:12]
    base_filename = f"{clean_name}_{safe_uid}"

    # 导出 JSON
    if export_format in ("all", "json"):
        json_path = output_dir / f"{base_filename}_profile.json"
        export_data = {
            "crawl_time": datetime.now().strftime("%Y-%m-%d %H:%M:%S"),
            "author": author_info,
            "video_count": len(videos),
            "videos": videos,
        }
        with open(json_path, "w", encoding="utf-8") as f:
            json.dump(export_data, f, ensure_ascii=False, indent=2)
        print(f"[✓] 完整数据 JSON 已导出: {json_path}")

    # 导出 CSV (带 UTF-8 BOM，Excel 双击直接无乱码打开)
    if export_format in ("all", "csv"):
        csv_path = output_dir / f"{base_filename}_videos.csv"
        headers = [
            "视频ID", "NonceID", "视频标题", "作者昵称", "作者ID", "发布时间",
            "时长(秒)", "分辨率", "点赞数", "评论数", "收藏数", "转发数",
            "BGM歌名", "BGM歌手", "话题标签", "绑定的公众号文章", "视频直链", "解密Key", "封面链接"
        ]
        with open(csv_path, "w", encoding="utf-8-sig", newline="") as f:
            writer = csv.writer(f)
            writer.writerow(headers)
            for v in videos:
                writer.writerow([
                    v["id"],
                    v["nonce_id"],
                    v["title"],
                    v["author"],
                    v["author_id"],
                    v["publish_time"],
                    v["duration_seconds"],
                    v["resolution"],
                    v["like_count"],
                    v["comment_count"],
                    v["fav_count"],
                    v["forward_count"],
                    v["music_name"],
                    v["music_singer"],
                    ", ".join(v["topics"]),
                    v["ext_reading_title"],
                    v["video_url"],
                    v["decrypt_key"],
                    v["cover_url"]
                ])
        print(f"[✓] 表格数据 CSV 已导出: {csv_path}")


def main():
    parser = argparse.ArgumentParser(description="微信视频号作者主页数据爬取与导出工具")
    parser.add_argument("-k", "--keyword", type=str, help="作者名称/昵称关键词（自动搜索并定位账号）")
    parser.add_argument("-u", "--username", type=str, help="作者唯一 username (如已知可直接指定)")
    parser.add_argument("-p", "--port", type=int, default=2026, help="wx_channel 本地 API 端口 (默认: 2026)")
    parser.add_argument("-m", "--max-pages", type=int, default=0, help="最大翻页数限制 (0 为不限制爬取全量，默认: 0)")
    parser.add_argument("-o", "--output", type=str, default="downloads", help="数据导出保存目录 (默认: downloads)")
    parser.add_argument("-f", "--format", choices=["all", "json", "csv"], default="all", help="导出格式: all, json, csv (默认: all)")

    args = parser.parse_args()

    if not args.keyword and not args.username:
        print("[-] 错误: 请至少提供 --keyword 或 --username 其中之一。")
        print("    例如: python scripts/crawl_author.py --keyword \"房主任\"")
        print("    例如: python scripts/crawl_author.py --username \"v2_060000231003b119ec83...\"")
        sys.exit(1)

    base_url = f"http://127.0.0.1:{args.port}"
    check_status(base_url)

    # 确定目标作者
    if args.username:
        author_info = {"nickname": "author", "username": args.username}
        username = args.username
    else:
        author_info = search_author(base_url, args.keyword)
        username = author_info["username"]

    # 执行爬取
    videos = crawl_author_feeds(base_url, username, author_info, max_pages=args.max_pages)
    if not videos:
        print("[!] 未抓取到任何视频数据。请确认目标作者主页是否存在公开发布的视频。")
        sys.exit(0)

    # 统计数据
    total_likes = sum(int(v.get("like_count") or 0) for v in videos)
    total_comments = sum(int(v.get("comment_count") or 0) for v in videos)
    total_forwards = sum(int(v.get("forward_count") or 0) for v in videos)

    print("\n========================================================")
    print(f"📊 爬取完成统计:")
    print(f"   作者: {author_info.get('nickname')} (ID: {username})")
    print(f"   视频总数: {len(videos)} 个")
    print(f"   累计获赞: {total_likes:,} | 累计评论: {total_comments:,} | 累计转发: {total_forwards:,}")
    print("========================================================")

    # 导出文件
    out_dir = Path(args.output).resolve()
    export_results(out_dir, author_info, videos, args.format)


if __name__ == "__main__":
    main()
