package api

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/utils"
	"wx_channel/internal/websocket"
)

func TestCommentProgressThrottleReportsChangesAndBoundsOutput(t *testing.T) {
	var throttle commentProgressThrottle
	now := time.Now()
	p := CommentExportProgress{Stage: "top_level_comments", TopLevelCount: 1}
	if !throttle.report(p, now) {
		t.Fatal("first progress was hidden")
	}
	for i := 0; i < 10000; i++ {
		p.TopLevelCount++
		if throttle.report(p, now.Add(time.Second)) {
			t.Fatal("fast page updates spammed the terminal")
		}
	}
	if !throttle.report(p, now.Add(5*time.Second)) || throttle.report(p, now.Add(time.Minute)) {
		t.Fatal("changed counts should report every five seconds; idle polling must stay silent")
	}
	p.Stage = "replies"
	if !throttle.report(p, now.Add(6*time.Second)) {
		t.Fatal("stage transition was hidden")
	}
}

func TestCommentTerminalSharedOwnerProgressAndFinalResult(t *testing.T) {
	const childEnv = "WX_CHANNEL_COMMENT_TERMINAL_TEST"
	if os.Getenv(childEnv) != "child" {
		command := exec.Command(os.Args[0], "-test.run=^TestCommentTerminalSharedOwnerProgressAndFinalResult$", "-test.v")
		command.Dir = t.TempDir()
		command.Env = append(os.Environ(), childEnv+"=child")
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("comment terminal integration failed: %v\n%s", err, output)
		}
		for _, want := range []string{"评论导出", "开始", "完成", "失败", "一级 2 条", "回复 3 条"} {
			if !strings.Contains(string(output), want) {
				t.Fatalf("terminal missing %q: %s", want, output)
			}
		}
		return
	}
	logPath := filepath.Join(t.TempDir(), "export.log")
	if err := utils.InitLoggerWithRotation(utils.INFO, logPath, 5); err != nil {
		t.Fatal(err)
	}
	defer utils.GetLogger().Close()
	service := &SearchService{resolveDownloadsDir: func() (string, error) { return t.TempDir(), nil }}
	service.callAPI = func(_ string, body interface{}, _ time.Duration) ([]byte, error) {
		req := body.(websocket.FeedCommentListBody)
		switch {
		case req.CommentID == "" && req.NextMarker == "":
			return []byte(`{"errCode":0,"data":{"commentInfo":[{"commentId":"1","expandCommentCount":3}],"countInfo":{"commentCount":5},"lastBuffer":"next"}}`), nil
		case req.CommentID == "":
			return []byte(`{"errCode":0,"data":{"commentInfo":[{"commentId":"2"}],"countInfo":{"commentCount":5}}}`), nil
		case req.NextMarker == "":
			return []byte(`{"errCode":0,"data":{"commentInfo":[{"commentId":"r1"}],"lastBuffer":"next"}}`), nil
		default:
			return []byte(`{"errCode":0,"data":{"commentInfo":[{"commentId":"r2"},{"commentId":"r3"}]}}`), nil
		}
	}
	var progress []CommentExportProgress
	result, err := service.exportFeedCommentsContext(context.Background(), ExportFeedCommentsRequest{ObjectID: "1", NonceID: "private-nonce", Title: "测试\n标题"}, func(p CommentExportProgress) { progress = append(progress, p) })
	if err != nil || result.TotalCount != 5 {
		t.Fatalf("export failed: %v %+v", err, result)
	}
	var completed, topPage, replyPage bool
	for _, p := range progress {
		if p.Stage == "top_level_comments" && p.TopLevelCount == 1 {
			topPage = true
		}
		if p.Stage == "replies" && p.ReplyCount == 1 && p.CompletedReplies == 0 {
			replyPage = true
		}
		if p.Stage == "replies" && p.CompletedReplies == 1 && p.TotalReplies == 1 && p.ReplyCount == 3 {
			completed = true
		}
	}
	if !completed || !topPage || !replyPage {
		t.Fatalf("missing intermediate page progress or incorrect completed root count: %+v", progress)
	}
	service.callAPI = func(string, interface{}, time.Duration) ([]byte, error) {
		return []byte(`{"errCode":-1,"errMsg":"private-nonce"}`), nil
	}
	if _, err := service.ExportFeedCommentsToFile(context.Background(), ExportFeedCommentsRequest{ObjectID: "2", NonceID: "private-nonce", Title: "失败测试"}); err == nil {
		t.Fatal("business error treated as successful export")
	}
	defer service.commentJobs.cancel()
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	log := string(raw)
	for phrase, count := range map[string]int{"[评论导出] 开始": 2, "[评论导出] 完成": 1, "[评论导出] 失败": 1} {
		if strings.Count(log, phrase) != count {
			t.Fatal(fmt.Sprintf("incorrect terminal outcome count for %q: %s", phrase, log))
		}
	}
	if strings.Contains(log, "private-nonce") || strings.Contains(log, "测试\n标题") {
		t.Fatal("raw API error or unescaped title leaked into logs")
	}
}
