#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
微信视频号 - 直播数据综合获取工具 (直播历史/回放下载/实时互动与弹幕复盘)
功能清单:
  1. 直播历史与回放 (mode: replay / history)
     - 抓取博主历史所有直播场次与回放列表 (开播时间、时长、在线场观、点赞数、回放直链与解密 Key)
     - 导出 Excel 友好 CSV (带 UTF-8 BOM) 与结构化 JSON
     - 支持 --download 自动下载回放流并解密保存为高清 MP4
  2. 实时互动与弹幕监听 (mode: monitor / interaction)
     - 实时捕获正在进行的直播间在线人数变化、点赞激增、弹幕发言、进房、打赏送礼与带货橱窗商品
     - 导出互动弹幕流明细表与全景复盘报告
  3. 直播录制 (mode: record)
     - 快速调用本地服务录制当前正在直播的音视频流

仅依赖 Python 标准库，无需安装任何第三方 pip 模块。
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


# ==================== 网络请求封装 ====================

def http_get(url: str, timeout: int = 30) -> dict:
    """发送 HTTP GET 请求并返回 JSON 数据"""
    req = urllib.request.Request(
        url,
        headers={
            "User-Agent": "wx-channel-live-crawler/1.0",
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
        raise RuntimeError(f"GET 请求失败 ({url}): {e}")


def http_post(url: str, payload: dict, timeout: int = 60) -> dict:
    """发送 HTTP POST 请求并返回 JSON 数据"""
    body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
    req = urllib.request.Request(
        url,
        data=body,
        headers={
            "User-Agent": "wx-channel-live-crawler/1.0",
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


def clean_html_tags(raw: str) -> str:
    """清除 HTML 实体与多余标签"""
    if not raw:
        return ""
    text = re.sub(r"<[^>]+>", "", raw)
    text = text.replace("&nbsp;", " ").replace("&amp;", "&").replace("&lt;", "<").replace("&gt;", ">")
    return text.strip()


def format_seconds(seconds: int) -> str:
    """秒数转换为 HH:MM:SS 格式"""
    if not seconds or seconds < 0:
        return "00:00:00"
    m, s = divmod(int(seconds), 60)
    h, m = divmod(m, 60)
    return f"{h:02d}:{m:02d}:{s:02d}"


def sanitize_filename(name: str) -> str:
    """过滤文件名非法字符"""
    return re.sub(r'[\\/:*?"<>|\r\n\t]', "_", name).strip()[:80]


# ==================== 历史直播与回放爬取 ====================

def check_status(base_url: str):
    """检查 wx_channel 本地服务及客户端就绪状态"""
    status_url = f"{base_url}/api/channels/status"
    try:
        data = http_get(status_url, timeout=5)
    except Exception as e:
        raise RuntimeError(
            f"无法连接到 wx_channel 服务 ({base_url})。\n"
            f"请先运行 wx_channel.exe 并确保代理/网络服务已启动。\n"
            f"错误详情: {e}"
        )

    code = data.get("code")
    status_data = data.get("data", {})
    if code != 0 and code != 200:
        raise RuntimeError(f"状态接口异常: {data.get('message', '未知错误')}")

    ready_clients = status_data.get("ready_clients", 0)
    live_ready = status_data.get("live_ready_clients", 0)
    print(f"[*] 服务端已就绪 (在线客户端: {ready_clients}, 直播回放就绪: {live_ready})")
    if ready_clients == 0:
        print("[!] 警告: 当前没有处于就绪状态的微信页面客户端，请在微信中打开视频号博主主页或直播间。")


def resolve_author_username(base_url: str, author_query: str) -> dict:
    """根据作者昵称或关键字搜索并解析 Finder Username"""
    search_url = f"{base_url}/api/channels/contact/search"
    print(f"[*] 正在搜索博主: {author_query} ...")
    resp = http_get(f"{search_url}?keyword={urllib.parse.quote(author_query)}&type=1")
    code = resp.get("code")
    if code != 0 and code != 200:
        raise RuntimeError(f"博主搜索接口失败: {resp.get('message', '未知错误')}")

    data = resp.get("data", {})
    contact_list = data.get("contactList") or data.get("list") or []
    if not contact_list:
        raise RuntimeError(f"未搜索到与 '{author_query}' 相关的视频号账号，请尝试直接提供 --username 参数。")

    first = contact_list[0]
    contact = first.get("contact", first)
    resolved = {
        "nickname": contact.get("nickname", author_query),
        "username": contact.get("username", ""),
        "auth_info": contact.get("authInfo", {}).get("authProfession", ""),
        "head_img": contact.get("headImgUrl", ""),
    }
    print(f"[+] 成功匹配博主: {resolved['nickname']} (ID: {resolved['username']})")
    return resolved


def fetch_live_history(base_url: str, username: str, delay: float = 0.5, max_items: int = 0) -> list:
    """全量分页爬取指定作者的直播历史与回放列表"""
    live_url = f"{base_url}/api/channels/contact/live/list"
    next_marker = ""
    page = 1
    all_sessions = []
    seen_ids = set()

    print(f"[*] 开始抓取账号直播历史 (Username: {username}) ...")

    while True:
        payload = {
            "username": username,
            "next_marker": next_marker,
            "page": page,
            "page_size": 20
        }
        resp = http_post(live_url, payload)
        code = resp.get("code")
        if code != 0 and code != 200:
            err_msg = resp.get("message", "未知错误")
            raise RuntimeError(f"拉取直播回放列表失败 (第 {page} 页): {err_msg}")

        data = resp.get("data", {})
        raw_list = data.get("object") or data.get("list") or []
        if not raw_list:
            if page == 1:
                print("[!] 未查询到任何历史直播记录 (该博主可能未开启直播回放或未曾开播)")
            break

        new_count = 0
        for item in raw_list:
            parsed = parse_live_session(item)
            if not parsed or parsed["live_id"] in seen_ids:
                continue
            seen_ids.add(parsed["live_id"])
            all_sessions.append(parsed)
            new_count += 1
            if max_items > 0 and len(all_sessions) >= max_items:
                break

        print(f"    第 {page} 页获取 {len(raw_list)} 场，新增 {new_count} 场，累计: {len(all_sessions)} 场")

        if max_items > 0 and len(all_sessions) >= max_items:
            print(f"[*] 已达到设定的最大场次数限制: {max_items}")
            break

        continue_flag = data.get("continueFlag", 0)
        last_buffer = data.get("lastBuffer") or data.get("next_marker", "")
        if not continue_flag or not last_buffer or new_count == 0:
            break

        next_marker = last_buffer
        page += 1
        time.sleep(delay)

    return all_sessions


def parse_live_session(item: dict) -> dict:
    """解析单个直播场次元数据与回放流"""
    if not item:
        return {}

    obj_desc = item.get("objectDesc", {})
    media_list = obj_desc.get("media", [])
    media = media_list[0] if media_list else {}
    live_info = item.get("liveInfo", {})
    contact = item.get("contact", {})

    live_id = str(live_info.get("liveId") or item.get("id") or "")
    if not live_id:
        return {}

    start_time_ts = int(live_info.get("startTime", 0))
    end_time_ts = int(live_info.get("endTime", 0))
    createtime_ts = int(item.get("createtime", 0))

    start_time_str = datetime.fromtimestamp(start_time_ts).strftime("%Y-%m-%d %H:%M:%S") if start_time_ts > 0 else ""
    end_time_str = datetime.fromtimestamp(end_time_ts).strftime("%Y-%m-%d %H:%M:%S") if end_time_ts > 0 else ""
    createtime_str = datetime.fromtimestamp(createtime_ts).strftime("%Y-%m-%d %H:%M:%S") if createtime_ts > 0 else ""

    # 时长获取
    duration_sec = int(live_info.get("duration", 0))
    if duration_sec <= 0 and media.get("spec"):
        specs = media.get("spec", [])
        if specs and specs[0].get("durationMs"):
            duration_sec = int(specs[0]["durationMs"]) // 1000

    # 回放直链与解密 Key
    url_base = media.get("url", "")
    url_token = media.get("urlToken", media.get("url_token", ""))
    full_replay_url = url_base
    if url_base and url_token:
        sep = "&" if "?" in url_base else "?"
        if "token=" not in url_base:
            full_replay_url = f"{url_base}{sep}token={url_token}"

    decode_key = str(media.get("decodeKey", media.get("decryptKey", "")))
    file_size = int(media.get("fileSize", 0))
    file_size_mb = round(file_size / (1024 * 1024), 2) if file_size > 0 else 0.0

    online_count = int(live_info.get("participantCount") or live_info.get("onlineCount") or live_info.get("totalViewerCount") or 0)
    like_count = int(live_info.get("likeCount", 0))

    specs = media.get("spec", [])
    resolution = ""
    if specs and specs[0]:
        w = specs[0].get("width")
        h = specs[0].get("height")
        if w and h:
            resolution = f"{w}x{h}"

    return {
        "live_id": live_id,
        "object_id": str(item.get("id", "")),
        "object_nonce_id": item.get("objectNonceId", ""),
        "title": clean_html_tags(obj_desc.get("description", "直播回放")),
        "author": contact.get("nickname", ""),
        "username": contact.get("username", ""),
        "start_time": start_time_str,
        "start_time_ts": start_time_ts,
        "end_time": end_time_str,
        "end_time_ts": end_time_ts,
        "createtime": createtime_str,
        "duration_seconds": duration_sec,
        "duration_formatted": format_seconds(duration_sec),
        "online_count": online_count,
        "like_count": like_count,
        "has_replay": bool(full_replay_url),
        "replay_url": full_replay_url,
        "decode_key": decode_key,
        "file_size_bytes": file_size,
        "file_size_mb": file_size_mb,
        "resolution": resolution,
        "cover_url": media.get("thumbUrl", media.get("coverUrl", "")),
    }


def export_live_history(sessions: list, author_name: str, output_dir: str, export_format: str = "all") -> dict:
    """将直播历史导出为 JSON 与 Excel UTF-8 BOM CSV"""
    Path(output_dir).mkdir(parents=True, exist_ok=True)
    clean_author = sanitize_filename(author_name) or "author"
    timestamp_tag = datetime.now().strftime("%Y%m%d_%H%M%S")
    prefix = f"{clean_author}_live_history_{timestamp_tag}"

    exported_files = []

    # 1. 导出 JSON
    if export_format in ("all", "json"):
        json_path = os.path.join(output_dir, f"{prefix}.json")
        payload = {
            "author": author_name,
            "export_time": datetime.now().strftime("%Y-%m-%d %H:%M:%S"),
            "total_sessions": len(sessions),
            "sessions": sessions
        }
        with open(json_path, "w", encoding="utf-8") as f:
            json.dump(payload, f, ensure_ascii=False, indent=2)
        exported_files.append(("直播历史 JSON", json_path))

    # 2. 导出 CSV (带 UTF-8 BOM 兼容 Excel)
    if export_format in ("all", "csv"):
        csv_path = os.path.join(output_dir, f"{prefix}.csv")
        with open(csv_path, "w", encoding="utf-8-sig", newline="") as f:
            writer = csv.writer(f)
            writer.writerow([
                "场次ID",
                "直播主题",
                "开播时间",
                "结束时间",
                "直播时长",
                "总场观/在线人数",
                "点赞总量",
                "是否开启回放",
                "回放文件大小(MB)",
                "视频分辨率",
                "回放下载直链",
                "解密Key",
                "封面图URL"
            ])
            for s in sessions:
                writer.writerow([
                    s["live_id"],
                    s["title"],
                    s["start_time"],
                    s["end_time"],
                    s["duration_formatted"],
                    s["online_count"],
                    s["like_count"],
                    "是" if s["has_replay"] else "否",
                    s["file_size_mb"],
                    s["resolution"],
                    s["replay_url"],
                    s["decode_key"],
                    s["cover_url"]
                ])
        exported_files.append(("直播历史明细 CSV", csv_path))

    return {"files": exported_files, "prefix": prefix}


def trigger_replay_download(base_url: str, session: dict, output_dir: str):
    """通过服务端的 download_video 接口提交直播回放下载解密任务"""
    if not session.get("replay_url"):
        print(f"[-] 场次 {session.get('live_id')} 未找到可用回放视频直链，跳过下载。")
        return

    download_api = f"{base_url}/__wx_channels_api/download_video"
    payload = {
        "videoId": f"live_replay_{session['live_id']}",
        "url": session["replay_url"],
        "videoUrl": session["replay_url"],
        "decryptKey": session["decode_key"],
        "title": f"【直播回放】{session['title']}",
        "author": session["author"],
        "resolution": session["resolution"],
        "coverUrl": session["cover_url"],
        "fileSize": session["file_size_bytes"]
    }
    try:
        resp = http_post(download_api, payload, timeout=10)
        if resp.get("success"):
            print(f"[+] 下载任务已提交: {session['title']} (大小: {session['file_size_mb']}MB)")
        else:
            print(f"[!] 下载任务响应异常: {resp.get('error', resp.get('message', '未知'))}")
    except Exception as e:
        print(f"[-] 提交下载失败 ({session['title']}): {e}")


# ==================== 直播实时互动与弹幕监听 ====================

def run_live_monitor(base_url: str, interval: float = 1.0, duration: int = 0, output_dir: str = "./downloads/live_data"):
    """实时监听正在进行的视频号直播间互动数据与弹幕流"""
    Path(output_dir).mkdir(parents=True, exist_ok=True)
    live_api = f"{base_url}/api/channels/live/interaction"
    print(f"[*] 启动直播间实时互动监听引擎 (轮询周期: {interval}s) ...")
    print("[*] 提示: 请在微信电脑端打开对应的视频号直播间即可自动捕获！按 Ctrl+C 可停止监听并导出复盘数据。\n")

    start_time = time.time()
    seen_message_ids = set()
    collected_messages = []
    viewer_curve = []
    like_curve = []
    current_live_info = {}

    try:
        while True:
            if duration > 0 and (time.time() - start_time) >= duration:
                print(f"\n[*] 达到设定监听时长 ({duration} 秒)，自动结束。")
                break

            try:
                resp = http_get(live_api, timeout=5)
            except Exception as e:
                time.sleep(interval)
                continue

            data = resp.get("data")
            if not data or not isinstance(data, dict):
                print(f"\r[-] 等待微信打开直播间... ({int(time.time() - start_time)}s)", end="", flush=True)
                time.sleep(interval)
                continue

            # 更新当前直播状态
            current_live_info = data
            live_id = data.get("liveId", "live")
            anchor = data.get("anchor", "主播")
            title = data.get("title", "直播")
            online = data.get("onlineCount", 0)
            likes = data.get("likeCount", 0)
            now_ts = time.time()

            viewer_curve.append((now_ts, online))
            like_curve.append((now_ts, likes))

            # 打印实时状态条
            status_line = f"\r[🔴正在直播] 主播: {anchor} | 在线: {online:,} 人 | 点赞: {likes:,} | 标题: {title[:20]}"
            sys.stdout.write(status_line + "\n")
            sys.stdout.flush()

            # 处理增量消息
            msgs = data.get("messages") or []
            new_msgs = 0
            for m in msgs:
                mid = m.get("id") or f"{m.get('type')}_{m.get('timestamp')}_{m.get('nickname')}_{m.get('content')}"
                if mid in seen_message_ids:
                    continue
                seen_message_ids.add(mid)
                collected_messages.append(m)
                new_msgs += 1

                # 终端美化打印互动事件
                mtype = m.get("type", "danmaku")
                nick = m.get("nickname", "观众")
                t_str = datetime.fromtimestamp(m.get("timestamp", now_ts)).strftime("%H:%M:%S")

                if mtype == "danmaku":
                    print(f"  [{t_str}] 💬 弹幕 | {nick}: {m.get('content', '')}")
                elif mtype == "like":
                    count = m.get("likeCount", 1)
                    print(f"  [{t_str}] ❤️ 点赞 | {nick} 点赞了 {count} 次")
                elif mtype == "enter":
                    print(f"  [{t_str}] 👋 进房 | {nick} 进来了")
                elif mtype == "gift":
                    gname = m.get("giftName", "礼物")
                    gcount = m.get("giftCount", 1)
                    print(f"  [{t_str}] 🎁 送礼 | {nick} 送出 {gname} x{gcount}")
                elif mtype == "product":
                    print(f"  [{t_str}] 🛒 橱窗 | 正在讲解: {m.get('content', '')}")
                elif mtype == "follow":
                    print(f"  [{t_str}] ⭐ 关注 | {nick} 关注了主播")

            time.sleep(interval)

    except KeyboardInterrupt:
        print("\n\n[*] 收到停止指令，正在生成直播复盘数据与互动明细...")

    # 导出复盘与明细
    export_live_monitor_summary(current_live_info, collected_messages, viewer_curve, like_curve, output_dir)


def export_live_monitor_summary(info: dict, messages: list, viewer_curve: list, like_curve: list, output_dir: str):
    """导出直播实时互动明细 CSV 与复盘分析报告"""
    live_id = sanitize_filename(info.get("liveId", f"live_{int(time.time())}"))
    anchor = sanitize_filename(info.get("anchor", "主播"))
    timestamp_tag = datetime.now().strftime("%Y%m%d_%H%M%S")
    prefix = f"{anchor}_{live_id}_{timestamp_tag}"

    # 1. 导出弹幕与互动明细 CSV
    csv_path = os.path.join(output_dir, f"{prefix}_interaction.csv")
    with open(csv_path, "w", encoding="utf-8-sig", newline="") as f:
        writer = csv.writer(f)
        writer.writerow([
            "消息ID",
            "事件类型",
            "发生时间",
            "观众昵称",
            "互动内容/发言",
            "礼物名称",
            "礼物数量",
            "点赞次数"
        ])
        for m in messages:
            ts = m.get("timestamp", 0)
            t_str = datetime.fromtimestamp(ts).strftime("%Y-%m-%d %H:%M:%S") if ts > 0 else ""
            writer.writerow([
                m.get("id", ""),
                m.get("type", "danmaku"),
                t_str,
                m.get("nickname", ""),
                m.get("content", ""),
                m.get("giftName", ""),
                m.get("giftCount", 0),
                m.get("likeCount", 0)
            ])

    # 2. 统计指标
    total_msgs = len(messages)
    danmaku_msgs = [m for m in messages if m.get("type") == "danmaku"]
    enter_msgs = [m for m in messages if m.get("type") == "enter"]
    like_events = [m for m in messages if m.get("type") == "like"]
    gift_events = [m for m in messages if m.get("type") == "gift"]

    unique_users = len(set(m.get("nickname") for m in messages if m.get("nickname")))
    danmaku_users = len(set(m.get("nickname") for m in danmaku_msgs if m.get("nickname")))

    peak_online = max([v[1] for v in viewer_curve], default=info.get("onlineCount", 0))
    final_likes = info.get("likeCount", 0)

    # 弹幕高频热词
    word_counter = Counter()
    for m in danmaku_msgs:
        words = re.findall(r"[\u4e00-\u9fa5a-zA-Z0-9]{2,10}", m.get("content", ""))
        word_counter.update(words)

    # 3. 导出复盘报告文本
    report_lines = [
        "=" * 65,
        "         微信视频号直播实时互动与数据复盘报告",
        "=" * 65,
        f"直播场次: {info.get('liveId', '未知')}",
        f"直播主题: {info.get('title', '未知')}",
        f"主播名称: {info.get('anchor', '未知')}",
        f"复盘导出时间: {datetime.now().strftime('%Y-%m-%d %H:%M:%S')}",
        "-" * 65,
        "【核心流量与互动指标】",
        f"  • 峰值在线人数: {peak_online:,} 人",
        f"  • 最终累计点赞: {final_likes:,} 次",
        f"  • 捕获互动事件总数: {total_msgs:,} 条",
        f"  • 弹幕发言总数: {len(danmaku_msgs):,} 条",
        f"  • 发言独立观众数: {danmaku_users:,} 人 (发言转化率: {round(danmaku_users / max(1, unique_users) * 100, 1)}%)",
        f"  • 进房事件记录: {len(enter_msgs):,} 次",
        f"  • 礼物打赏笔数: {len(gift_events):,} 笔",
        "-" * 65,
        "【弹幕高频热词 Top 10】"
    ]
    if word_counter:
        for idx, (word, count) in enumerate(word_counter.most_common(10), 1):
            report_lines.append(f"  {idx:2d}. {word:<12} (提及 {count} 次)")
    else:
        report_lines.append("  (暂无高频热词)")

    report_lines.extend([
        "=" * 65,
        f"[✓] 弹幕互动数据已保存至: {csv_path}"
    ])
    report_text = "\n".join(report_lines)

    report_path = os.path.join(output_dir, f"{prefix}_report.txt")
    with open(report_path, "w", encoding="utf-8") as f:
        f.write(report_text)

    print("\n" + report_text)
    print(f"\n[+] 复盘报告已生成: {report_path}")


# ==================== 命令行主入口 ====================

def main():
    parser = argparse.ArgumentParser(
        description="微信视频号 - 直播数据综合获取工具 (直播历史/回放下载/实时互动与弹幕复盘)"
    )
    parser.add_argument(
        "-m", "--mode",
        choices=["replay", "history", "monitor", "interaction", "record"],
        default="replay",
        help="工作模式: replay/history (历史回放), monitor/interaction (实时互动/弹幕), record (直播录制)"
    )
    parser.add_argument("-a", "--author", default="", help="博主昵称或搜索关键词 (自动检索并解析 Username)")
    parser.add_argument("-u", "--username", default="", help="博主 Finder Username (形如 v2_xxx@finder)")
    parser.add_argument("--base-url", default="http://127.0.0.1:2024", help="wx_channel 本地服务地址 (默认: http://127.0.0.1:2024)")
    parser.add_argument("-o", "--output-dir", default="./downloads/live_data", help="数据导出保存目录 (默认: ./downloads/live_data)")
    parser.add_argument("--download", action="store_true", help="是否自动下载回放流视频文件")
    parser.add_argument("--max-items", type=int, default=0, help="最多抓取直播场次数 (0 为不限制全量抓取)")
    parser.add_argument("--delay", type=float, default=0.5, help="历史分页抓取间隔秒数 (默认: 0.5s)")
    parser.add_argument("--interval", type=float, default=1.0, help="实时互动监听轮询间隔秒数 (默认: 1.0s)")
    parser.add_argument("--duration", type=int, default=0, help="实时监听持续秒数 (0 为持续监听直到手动 Ctrl+C)")
    parser.add_argument("--format", choices=["all", "json", "csv"], default="all", help="导出文件格式 (默认: all)")

    args = parser.parse_args()

    mode = args.mode.lower()
    if mode in ("replay", "history"):
        check_status(args.base_url)
        username = args.username.strip()
        author_name = args.author.strip()

        if not username:
            if not author_name:
                print("[-] 错误: 请指定博主名称 (-a / --author) 或 Username (-u / --username)")
                sys.exit(1)
            contact = resolve_author_username(args.base_url, author_name)
            username = contact["username"]
            author_name = contact["nickname"]

        if not author_name:
            author_name = username

        sessions = fetch_live_history(args.base_url, username, delay=args.delay, max_items=args.max_items)
        if not sessions:
            print("[!] 未抓取到任何历史直播记录。")
            return

        export_res = export_live_history(sessions, author_name, args.output_dir, export_format=args.format)
        print("\n[+] 导出完成！已生成以下数据文件:")
        for label, path in export_res["files"]:
            print(f"    • {label}: {path}")

        if args.download:
            print("\n[*] 正在提交直播回放下载队列 ...")
            replay_count = 0
            for s in sessions:
                if s.get("has_replay"):
                    trigger_replay_download(args.base_url, s, args.output_dir)
                    replay_count += 1
            print(f"[✓] 已为 {replay_count} 场开启回放的直播提交自动下载！")

    elif mode in ("monitor", "interaction"):
        check_status(args.base_url)
        run_live_monitor(args.base_url, interval=args.interval, duration=args.duration, output_dir=args.output_dir)

    elif mode == "record":
        check_status(args.base_url)
        print("[*] 正在准备录制当前直播间...")
        # 录制当前活动直播间
        live_api = f"{args.base_url}/api/channels/live/interaction"
        try:
            resp = http_get(live_api, timeout=5)
            data = resp.get("data")
            if not data or not data.get("streamUrl"):
                print("[-] 未在微信中检测到活跃的直播流地址，请确保已打开视频号直播间！")
                sys.exit(1)
            rec_api = f"{args.base_url}/__wx_channels_api/download_live"
            rec_payload = {
                "videoId": f"live_rec_{data.get('liveId', int(time.time()))}",
                "streamUrl": data["streamUrl"],
                "title": data.get("title", "实时直播录制"),
                "author": data.get("anchor", "主播")
            }
            rec_resp = http_post(rec_api, rec_payload, timeout=10)
            if rec_resp.get("success"):
                print(f"[✓] 直播录制任务已成功启动！保存路径: {rec_resp.get('path', '默认下载目录')}")
            else:
                print(f"[-] 启动录制失败: {rec_resp.get('error', '未知错误')}")
        except Exception as e:
            print(f"[-] 录制请求发生错误: {e}")


if __name__ == "__main__":
    main()
