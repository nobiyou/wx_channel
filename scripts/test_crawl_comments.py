#!/usr/bin/env python3
# -*- coding: utf-8 -*-
import unittest
import os
import json
import tempfile
import sys
from pathlib import Path

# 添加当前目录以导入 crawl_comments
sys.path.insert(0, os.path.dirname(__file__))
from crawl_comments import (
    classify_sentiment_and_intent,
    extract_keywords,
    analyze_comment_corpus,
    format_report_text,
    export_files,
    flatten_comments
)


class TestCrawlComments(unittest.TestCase):
    def test_sentiment_and_intent_classification(self):
        # 1. 购买意向测试
        res1 = classify_sentiment_and_intent("这个多少钱啊？求个链接谢谢！")
        self.assertTrue(res1["has_purchase_intent"])
        self.assertEqual(res1["intent"], "购买/咨询意向")
        self.assertEqual(res1["sentiment"], "疑问/痛点")

        # 2. 痛点与求助测试
        res2 = classify_sentiment_and_intent("小白请问这个具体该怎么做？有教程吗？")
        self.assertFalse(res2["has_purchase_intent"])
        self.assertEqual(res2["intent"], "痛点/求助提问")
        self.assertEqual(res2["sentiment"], "疑问/痛点")

        # 3. 正向夸赞认同测试
        res3 = classify_sentiment_and_intent("讲得太棒了，非常实用，果断收藏点赞！")
        self.assertFalse(res3["has_purchase_intent"])
        self.assertEqual(res3["intent"], "正向夸赞/认同")
        self.assertEqual(res3["sentiment"], "正向夸赞")

        # 4. 负面质疑与避坑测试
        res4 = classify_sentiment_and_intent("纯粹是骗人的，割韭菜，千万别买，踩大坑！")
        self.assertFalse(res4["has_purchase_intent"])
        self.assertEqual(res4["intent"], "避坑/负面质疑")
        self.assertEqual(res4["sentiment"], "负面质疑/吐槽")

        # 5. 普通中性日常打卡测试
        res5 = classify_sentiment_and_intent("打卡第5天，签到看看。")
        self.assertFalse(res5["has_purchase_intent"])
        self.assertEqual(res5["sentiment"], "中性互动")

    def test_tree_aggregation_and_reporting(self):
        # 模拟树形结构
        mock_tree = [
            {
                "level": 1,
                "comment_id": "root_1",
                "root_comment_id": "root_1",
                "reply_comment_id": "",
                "reply_content": "",
                "username": "user_a",
                "nickname": "张三",
                "content": "这套方案非常实用，讲得很透彻！",
                "create_time": 1700000000,
                "publish_time": "2023-11-15 10:00:00",
                "like_count": 128,
                "expand_comment_count": 2,
                "region": "北京",
                "sentiment": "正向夸赞",
                "intent": "正向夸赞/认同",
                "has_purchase_intent": False,
                "keywords": ["实用", "透彻"],
                "replies": [
                    {
                        "level": 2,
                        "comment_id": "sub_1_1",
                        "root_comment_id": "root_1",
                        "reply_comment_id": "root_1",
                        "reply_content": "这套方案非常实用...",
                        "username": "user_b",
                        "nickname": "李四",
                        "content": "请问多少钱可以在哪里买到？求个链接！",
                        "create_time": 1700001000,
                        "publish_time": "2023-11-15 10:15:00",
                        "like_count": 15,
                        "expand_comment_count": 0,
                        "region": "广东",
                        "sentiment": "疑问/痛点",
                        "intent": "购买/咨询意向",
                        "has_purchase_intent": True,
                        "keywords": ["多少钱", "求链接"],
                        "replies": []
                    },
                    {
                        "level": 2,
                        "comment_id": "sub_1_2",
                        "root_comment_id": "root_1",
                        "reply_comment_id": "sub_1_1",
                        "reply_content": "请问多少钱...",
                        "username": "user_c",
                        "nickname": "王五",
                        "content": "作者橱窗里有，直接进去就能买。",
                        "create_time": 1700002000,
                        "publish_time": "2023-11-15 10:30:00",
                        "like_count": 8,
                        "expand_comment_count": 0,
                        "region": "浙江",
                        "sentiment": "中性互动",
                        "intent": "购买/咨询意向",
                        "has_purchase_intent": True,
                        "keywords": ["橱窗"],
                        "replies": []
                    }
                ]
            },
            {
                "level": 1,
                "comment_id": "root_2",
                "root_comment_id": "root_2",
                "reply_comment_id": "",
                "reply_content": "",
                "username": "user_d",
                "nickname": "赵六",
                "content": "试过了不好用，感觉被坑了。",
                "create_time": 1700003000,
                "publish_time": "2023-11-15 11:00:00",
                "like_count": 5,
                "expand_comment_count": 0,
                "region": "上海",
                "sentiment": "负面质疑/吐槽",
                "intent": "避坑/负面质疑",
                "has_purchase_intent": False,
                "keywords": ["不好用", "坑"],
                "replies": []
            }
        ]

        video_info = {
            "object_id": "export_test123",
            "nonce_id": "nonce_test456",
            "title": "测试爆款视频",
            "author": "创作者小明"
        }

        # 测试展平
        flat = flatten_comments(mock_tree)
        self.assertEqual(len(flat), 4)

        # 测试聚合分析
        analysis = analyze_comment_corpus(mock_tree, video_info)
        summary = analysis["summary"]
        self.assertEqual(summary["total_comments"], 4)
        self.assertEqual(summary["root_comments_count"], 2)
        self.assertEqual(summary["replies_count"], 2)
        self.assertEqual(summary["reply_ratio"], 1.0)
        self.assertEqual(summary["total_likes"], 156)
        self.assertEqual(summary["max_likes"], 128)
        self.assertEqual(summary["purchase_leads_count"], 2)

        # 检查神评第一名
        self.assertEqual(analysis["top_liked_comments"][0]["nickname"], "张三")

        # 检查报告生成
        report_text = format_report_text(analysis)
        self.assertIn("测试爆款视频", report_text)
        self.assertIn("张三", report_text)
        self.assertIn("互动大盘总览", report_text)

        # 测试导出功能
        with tempfile.TemporaryDirectory() as tmpdir:
            export_files(mock_tree, analysis, video_info, tmpdir, "all")
            files = os.listdir(tmpdir)
            self.assertTrue(any(f.endswith("_comments_tree.json") for f in files))
            self.assertTrue(any(f.endswith("_comments.csv") for f in files))
            self.assertTrue(any(f.endswith("_analysis.json") for f in files))
            self.assertTrue(any(f.endswith("_report.txt") for f in files))


if __name__ == "__main__":
    unittest.main()
