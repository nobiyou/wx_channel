package api

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/utils"
	"wx_channel/internal/websocket"
)

const testCommentFileBytes = 5 * 1024 * 1024

type savedCommentManifest struct {
	Format        string `json:"format"`
	Completed     bool   `json:"completed"`
	PartDirectory string `json:"partDirectory"`
	PartPattern   string `json:"partPattern"`
	PartCount     int    `json:"partCount"`
	TotalCount    int    `json:"totalCount"`
	TopLevelCount int    `json:"topLevelCount"`
	ReplyCount    int    `json:"replyCount"`
}

func commentFixtures(count int) []map[string]interface{} {
	items := make([]map[string]interface{}, count)
	for i := range items {
		items[i] = map[string]interface{}{"commentId": fmt.Sprintf("18446744073%09d", i), "content": fmt.Sprintf("评论 %d", i)}
	}
	return items
}

func readCommentParts(t *testing.T, indexPath string, complete bool) (savedCommentManifest, []map[string]interface{}) {
	t.Helper()
	data, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	var index savedCommentManifest
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatal(err)
	}
	if index.Format != "wx-channel-comments-parts-v1" || index.Completed != complete || index.PartCount < 2 {
		t.Fatalf("missing partition manifest: %+v", index)
	}
	if index.PartPattern != "part-%06d.json" || filepath.Base(index.PartDirectory) != index.PartDirectory {
		t.Fatalf("unsafe or unreadable part locations: %+v", index)
	}
	var records []map[string]interface{}
	for part := 1; part <= index.PartCount; part++ {
		path := filepath.Join(filepath.Dir(indexPath), index.PartDirectory, fmt.Sprintf(index.PartPattern, part))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) > testCommentFileBytes {
			t.Fatalf("part %d is %d bytes", part, len(data))
		}
		var file struct {
			ObjectID    string                   `json:"objectId"`
			Format      string                   `json:"format"`
			PartIndex   int                      `json:"partIndex"`
			CommentInfo []map[string]interface{} `json:"commentInfo"`
		}
		if err := json.Unmarshal(data, &file); err != nil {
			t.Fatal(err)
		}
		if file.ObjectID != "video-1" || file.Format != "wx-channel-comments-part-v1" || file.PartIndex != part || len(file.CommentInfo) > 1000 || len(file.CommentInfo) == 0 {
			t.Fatalf("invalid comment part %d: count=%d format=%q", part, len(file.CommentInfo), file.Format)
		}
		records = append(records, file.CommentInfo...)
	}
	return index, records
}

func assertAllCommentJSONBounded(t *testing.T, dir string) {
	t.Helper()
	if err := filepath.WalkDir(dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(data) > testCommentFileBytes || !json.Valid(data) {
			t.Fatalf("invalid or oversized JSON: %s (%d bytes)", path, len(data))
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCommentExportPartitionsOneHundredThousandRecords(t *testing.T) {
	dir := t.TempDir()
	req := ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce-1", Title: "十万条评论"}
	p, err := newCommentExportPersistence(dir, req)
	if err != nil {
		t.Fatal(err)
	}
	path, _, err := p.Finalize(req, commentFixtures(100000), 100000, 0, "finderGetCommentList")
	if err != nil {
		t.Fatal(err)
	}
	index, records := readCommentParts(t, path, true)
	if index.PartCount != 100 || index.TotalCount != 100000 || index.TopLevelCount != 100000 || len(records) != 100000 {
		t.Fatalf("lost records: %+v, read %d", index, len(records))
	}
	seen := make(map[string]bool, len(records))
	for _, record := range records {
		id := record["commentId"].(string)
		if seen[id] {
			t.Fatalf("duplicate comment ID %s", id)
		}
		seen[id] = true
	}
	assertAllCommentJSONBounded(t, dir)
}

func TestCommentExportPartitionsByActualUTF8AndJSONEscapeBytes(t *testing.T) {
	for _, content := range []string{strings.Repeat("中文🙂", 90000), strings.Repeat("<>&\"\n", 90000)} {
		dir := t.TempDir()
		req := ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce-1", Title: "字节上限"}
		p, err := newCommentExportPersistence(dir, req)
		if err != nil {
			t.Fatal(err)
		}
		items := commentFixtures(12)
		for _, item := range items {
			item["content"] = content
		}
		path, _, err := p.Finalize(req, items, 12, 0, "finderGetCommentList")
		if err != nil {
			t.Fatal(err)
		}
		_, records := readCommentParts(t, path, true)
		if len(records) != 12 {
			t.Fatalf("record count = %d", len(records))
		}
		for _, record := range records {
			if record["content"] != content {
				t.Fatal("comment content was truncated")
			}
		}
		assertAllCommentJSONBounded(t, dir)
	}
}

func TestCommentExportCountsRepliesAndRetainsTheirRootAcrossParts(t *testing.T) {
	dir := t.TempDir()
	req := ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce-1", Title: "大量回复"}
	p, err := newCommentExportPersistence(dir, req)
	if err != nil {
		t.Fatal(err)
	}
	root := commentFixtures(1)[0]
	replies := commentFixtures(2505)
	for i, reply := range replies {
		reply["commentId"] = fmt.Sprintf("reply-%d", i)
		reply["replyCommentId"] = "preserve-original-reply-target"
	}
	root["levelTwoComment"] = replies
	path, _, err := p.Finalize(req, []map[string]interface{}{root}, 2506, 2505, "finderGetCommentList")
	if err != nil {
		t.Fatal(err)
	}
	index, records := readCommentParts(t, path, true)
	if index.TotalCount != 2506 || index.ReplyCount != 2505 || index.TopLevelCount != 1 || len(records) != 2506 {
		t.Fatalf("reply count mismatch: %+v, read %d", index, len(records))
	}
	for _, record := range records[1:] {
		if record["rootCommentId"] != root["commentId"] || record["replyCommentId"] != "preserve-original-reply-target" {
			t.Fatal("reply relationship was lost")
		}
		if len(record["levelTwoComment"].([]interface{})) != 0 {
			t.Fatal("partition kept a second nested copy of replies")
		}
	}
	assertAllCommentJSONBounded(t, dir)
}

func TestCommentExportSmallFilePreservesLegacyNestedJSON(t *testing.T) {
	dir := t.TempDir()
	req := ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce-1", Title: "小文件"}
	p, err := newCommentExportPersistence(dir, req)
	if err != nil {
		t.Fatal(err)
	}
	items := commentFixtures(1)
	items[0]["levelTwoComment"] = commentFixtures(999)
	path, _, err := p.Finalize(req, items, 1000, 999, "finderGetCommentList")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved commentExportFile
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if len(saved.CommentInfo) != 1 || len(saved.CommentInfo[0].LevelTwoComment) != 999 || strings.Contains(string(data), `"format"`) {
		t.Fatal("small file no longer follows the legacy nested schema")
	}
	assertAllCommentJSONBounded(t, dir)
}

func TestCommentExportCheckpointIsBoundedAndFinalizationCleansOnlyItsOwnFiles(t *testing.T) {
	dir := t.TempDir()
	req := ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce-1", Title: "检查点"}
	p, err := newCommentExportPersistence(dir, req)
	if err != nil {
		t.Fatal(err)
	}
	items := commentFixtures(2300)
	if err := p.SaveCheckpoint(req, items, 2300, 0, "finderGetCommentList.partial"); err != nil {
		t.Fatal(err)
	}
	checkpointPath := p.savePath + commentExportCheckpointSuffix
	index, _ := readCommentParts(t, checkpointPath, false)
	oldPartsDir := filepath.Join(filepath.Dir(checkpointPath), index.PartDirectory)
	assertAllCommentJSONBounded(t, dir)
	if err := p.SaveCheckpoint(req, items, 2300, 0, "finderGetCommentList.partial"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPartsDir); !os.IsNotExist(err) {
		t.Fatalf("replaced checkpoint parts were retained: %v", err)
	}
	index, _ = readCommentParts(t, checkpointPath, false)
	oldPartsDir = filepath.Join(filepath.Dir(checkpointPath), index.PartDirectory)
	previous, err := os.ReadFile(checkpointPath)
	if err != nil {
		t.Fatal(err)
	}
	other, err := newCommentExportPersistence(dir, req)
	if err != nil {
		t.Fatal(err)
	}
	if other.savePath == p.savePath {
		t.Fatal("another export can overwrite the unfinished checkpoint")
	}
	if _, _, err := other.Finalize(req, commentFixtures(1), 1, 0, "finderGetCommentList"); err != nil {
		t.Fatal(err)
	}
	unchanged, err := os.ReadFile(checkpointPath)
	if err != nil || string(unchanged) != string(previous) {
		t.Fatal("another export modified the checkpoint")
	}
	if _, _, err := p.Finalize(req, items, 2300, 0, "finderGetCommentList"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(checkpointPath); !os.IsNotExist(err) {
		t.Fatalf("checkpoint was not cleaned: %v", err)
	}
	if _, err := os.Stat(oldPartsDir); !os.IsNotExist(err) {
		t.Fatalf("obsolete checkpoint parts were not cleaned: %v", err)
	}
	if _, err := os.Stat(other.savePath); err != nil {
		t.Fatal("another export was removed", err)
	}
	assertAllCommentJSONBounded(t, dir)
}

func TestCommentExportOversizedEntryFailsWithoutDestroyingCheckpoint(t *testing.T) {
	dir := t.TempDir()
	req := ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce-1", Title: "单条过大"}
	p, err := newCommentExportPersistence(dir, req)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SaveCheckpoint(req, commentFixtures(1), 1, 0, "finderGetCommentList.partial"); err != nil {
		t.Fatal(err)
	}
	checkpointPath := p.savePath + commentExportCheckpointSuffix
	before, err := os.ReadFile(checkpointPath)
	if err != nil {
		t.Fatal(err)
	}
	items := commentFixtures(1100)
	items[1099]["content"] = strings.Repeat("x", testCommentFileBytes)
	if _, _, err := p.Finalize(req, items, 1100, 0, "finderGetCommentList"); err == nil {
		t.Fatal("oversized single comment was silently accepted")
	}
	after, err := os.ReadFile(checkpointPath)
	if err != nil || string(after) != string(before) {
		t.Fatal("failed export destroyed the previous checkpoint")
	}
	if _, err := os.Stat(p.savePath); !os.IsNotExist(err) {
		t.Fatal("failed export published a completed result")
	}
	parts, err := filepath.Glob(filepath.Join(p.saveDir, "comment-parts-*"))
	if err != nil || len(parts) != 0 {
		t.Fatalf("failed export leaked unreferenced parts: %v, %v", parts, err)
	}
	assertAllCommentJSONBounded(t, dir)
}

func TestCommentExportServiceReportsPartitionedResult(t *testing.T) {
	dir := t.TempDir()
	calls := 0
	items := commentFixtures(1001)
	service := &SearchService{
		resolveDownloadsDir: func() (string, error) { return dir, nil },
		callAPI: func(_ string, body interface{}, _ time.Duration) ([]byte, error) {
			calls++
			request := body.(websocket.FeedCommentListBody)
			var response feedCommentAPIResponse
			if request.NextMarker == "" {
				response.Data.CommentInfo, response.Data.LastBuffer = items[:500], "next"
			} else if request.NextMarker == "next" {
				response.Data.CommentInfo = items[500:]
			} else {
				t.Fatalf("unexpected cursor %q", request.NextMarker)
			}
			return json.Marshal(response)
		},
	}
	result, err := service.exportFeedComments(ExportFeedCommentsRequest{ObjectID: "video-1", NonceID: "nonce", Title: "接口分片"})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || !result.Partitioned || result.FileCount != 2 || result.TopLevelCount != 1001 || result.TotalCount != 1001 {
		t.Fatalf("incorrect export result: %+v, calls=%d", result, calls)
	}
	_, records := readCommentParts(t, result.SavedPath, true)
	if len(records) != 1001 {
		t.Fatal("pagination lost records")
	}
	partials, err := filepath.Glob(filepath.Join(filepath.Dir(result.SavedPath), "*.partial.json"))
	if err != nil || len(partials) != 0 {
		t.Fatalf("completed job kept a checkpoint: %v", err)
	}
	parts, err := filepath.Glob(filepath.Join(filepath.Dir(result.SavedPath), "comment-parts-*"))
	if err != nil || len(parts) != 1 {
		t.Fatalf("expected only final part directory: %v, %v", parts, err)
	}
	assertAllCommentJSONBounded(t, dir)
}

func TestCommentExportMetadataAndLongPathsRespectLimits(t *testing.T) {
	t.Run("metadata", func(t *testing.T) {
		dir := t.TempDir()
		_, err := newCommentExportPersistence(dir, ExportFeedCommentsRequest{Title: strings.Repeat("<", testCommentFileBytes/6+1)})
		if err == nil {
			t.Fatal("oversized JSON metadata was accepted")
		}
		assertAllCommentJSONBounded(t, dir)
	})
	t.Run("long paths", func(t *testing.T) {
		dir := t.TempDir()
		if extra := 180 - utils.UTF16Length(dir); extra > 0 {
			dir = filepath.Join(dir, strings.Repeat("p", extra))
		}
		req := ExportFeedCommentsRequest{ObjectID: "video-1", Title: strings.Repeat("长标题🙂", 30)}
		first, err := newCommentExportPersistence(dir, req)
		if err != nil {
			t.Fatal(err)
		}
		second, err := newCommentExportPersistence(dir, req)
		if err != nil {
			t.Fatal(err)
		}
		if first.savePath == second.savePath || filepath.Ext(first.savePath) != ".json" || filepath.Ext(second.savePath) != ".json" {
			t.Fatal("long filenames lost their extension or collision suffix")
		}
		for _, snapshot := range []*commentExportPersistence{first, second} {
			if utils.UTF16Length(snapshot.savePath+commentExportCheckpointSuffix) > utils.MaxDownloadPathLengthUTF16 {
				t.Fatal("checkpoint path exceeds the Windows path budget")
			}
			if _, _, err := snapshot.Finalize(req, commentFixtures(1), 1, 0, "finderGetCommentList"); err != nil {
				t.Fatal(err)
			}
		}
	})
}
