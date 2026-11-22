#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
单元测试套件: 测试 scripts/crawl_live.py 的核心数据解析、指标运算与导出功能
"""

import unittest
import os
import tempfile
import json
import csv
import sys

# 添加当前脚本所在目录到 sys.path
sys.path.insert(0, os.path.dirname(__file__))

from crawl_live import (
    clean_html_tags,
    format_seconds,
    parse_live_session,
    export_live_history,
    export_live_monitor_summary
)


class TestCrawlLive(unittest.TestCase):

    def test_clean_html_tags(self):
        raw = "<span>直播主题&nbsp;&amp;&lt;测试&gt;</span>"
        cleaned = clean_html_tags(raw)
        self.assertEqual(cleaned, "直播主题 &<测试>")

    def test_format_seconds(self):
        self.assertEqual(format_seconds(0), "00:00:00")
        self.assertEqual(format_seconds(65), "00:01:05")
        self.assertEqual(format_seconds(3665), "01:01:05")

    def test_parse_live_session(self):
        raw_item = {
            "id": "18446744073709551615",
            "objectNonceId": "nonce_abc123",
            "objectDesc": {
                "description": "2026年年度战略发布会 <b>全程高清</b>",
                "media": [{
                    "url": "https://finder.video.qq.com/stodownload?encfilekey=123",
                    "urlToken": "token_xyz",
                    "decodeKey": "9876543210",
                    "fileSize": 104857600,  # 100 MB
                    "thumbUrl": "https://example.com/cover.jpg",
                    "spec": [{
                        "width": 1920,
                        "height": 1080,
                        "durationMs": 7200000  # 2 hours
                    }]
                }]
            },
            "contact": {
                "nickname": "科技前沿",
                "username": "v2_060000test@finder"
            },
            "liveInfo": {
                "liveId": "live_88888",
                "startTime": 1700000000,
                "endTime": 1700007200,
                "duration": 7200,
                "onlineCount": 56000,
                "likeCount": 128000
            }
        }

        parsed = parse_live_session(raw_item)
        self.assertEqual(parsed["live_id"], "live_88888")
        self.assertEqual(parsed["title"], "2026年年度战略发布会 全程高清")
        self.assertEqual(parsed["author"], "科技前沿")
        self.assertEqual(parsed["duration_seconds"], 7200)
        self.assertEqual(parsed["duration_formatted"], "02:00:00")
        self.assertEqual(parsed["online_count"], 56000)
        self.assertEqual(parsed["like_count"], 128000)
        self.assertTrue(parsed["has_replay"])
        self.assertIn("token=token_xyz", parsed["replay_url"])
        self.assertEqual(parsed["decode_key"], "9876543210")
        self.assertEqual(parsed["file_size_mb"], 100.0)
        self.assertEqual(parsed["resolution"], "1920x1080")

    def test_export_live_history(self):
        sessions = [{
            "live_id": "live_1",
            "title": "测试直播场次1",
            "start_time": "2026-11-22 10:00:00",
            "end_time": "2026-11-22 11:30:00",
            "duration_formatted": "01:30:00",
            "online_count": 12000,
            "like_count": 50000,
            "has_replay": True,
            "file_size_mb": 500.5,
            "resolution": "1080x1920",
            "replay_url": "https://example.com/replay1.mp4",
            "decode_key": "key123",
            "cover_url": "https://example.com/cover1.jpg"
        }]

        with tempfile.TemporaryDirectory() as tmp_dir:
            res = export_live_history(sessions, "测试博主", tmp_dir, export_format="all")
            files = dict(res["files"])
            self.assertIn("直播历史 JSON", files)
            self.assertIn("直播历史明细 CSV", files)

            # 验证 JSON
            with open(files["直播历史 JSON"], "r", encoding="utf-8") as f:
                data = json.load(f)
                self.assertEqual(data["total_sessions"], 1)
                self.assertEqual(data["sessions"][0]["live_id"], "live_1")

            # 验证 CSV (带 UTF-8 BOM)
            with open(files["直播历史明细 CSV"], "r", encoding="utf-8-sig") as f:
                reader = csv.reader(f)
                rows = list(reader)
                self.assertEqual(len(rows), 2)  # 表头 + 1 行
                self.assertEqual(rows[1][0], "live_1")
                self.assertEqual(rows[1][1], "测试直播场次1")
                self.assertEqual(rows[1][7], "是")

    def test_export_live_monitor_summary(self):
        info = {
            "liveId": "live_rec_test",
            "anchor": "测试主播",
            "title": "新品发布带货",
            "onlineCount": 3500,
            "likeCount": 9999
        }
        messages = [
            {"id": "1", "type": "danmaku", "nickname": "用户A", "content": "主播好用吗？", "timestamp": 1700000010},
            {"id": "2", "type": "like", "nickname": "用户B", "likeCount": 10, "timestamp": 1700000015},
            {"id": "3", "type": "gift", "nickname": "用户C", "giftName": "爱心", "giftCount": 5, "timestamp": 1700000020},
        ]
        viewer_curve = [(1700000000, 3000), (1700000030, 3500)]
        like_curve = [(1700000000, 8000), (1700000030, 9999)]

        with tempfile.TemporaryDirectory() as tmp_dir:
            export_live_monitor_summary(info, messages, viewer_curve, like_curve, tmp_dir)
            files = os.listdir(tmp_dir)
            has_csv = any(f.endswith("_interaction.csv") for f in files)
            has_txt = any(f.endswith("_report.txt") for f in files)
            self.assertTrue(has_csv, "应该生成互动明细 CSV")
            self.assertTrue(has_txt, "应该生成复盘报告 TXT")


if __name__ == "__main__":
    unittest.main()
