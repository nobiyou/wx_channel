package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDownloadVideoRejectsMethod(t *testing.T) {
	service := NewSearchService(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/channels/download", nil)
	w := httptest.NewRecorder()

	service.DownloadVideo(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusMethodNotAllowed)
	}
}

func TestDownloadVideoRejectsEmptyRequest(t *testing.T) {
	service := NewSearchService(nil)
	body := bytes.NewBufferString(`{}`)
	req := httptest.NewRequest(http.MethodPost, "/api/channels/download", body)
	w := httptest.NewRecorder()

	service.DownloadVideo(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

func TestDownloadVideoSuccess(t *testing.T) {
	tmpDir := t.TempDir()

	// Mock video server
	videoContent := []byte("mock-encrypted-video-payload-1234567890")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(videoContent)
	}))
	defer ts.Close()

	service := NewSearchService(nil)
	payload := ChannelDownloadRequest{
		VideoID:   "video_test_123",
		Title:     "测试视频标题",
		Author:    "测试博主",
		VideoURL:  ts.URL,
		TargetDir: tmpDir,
		Force:     true,
	}
	bodyBytes, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/api/channels/download", bytes.NewBuffer(bodyBytes))
	w := httptest.NewRecorder()

	service.DownloadVideo(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}

	var resp struct {
		Code int                     `json:"code"`
		Data ChannelDownloadResponse `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("parse response failed: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("resp code = %d, want 0", resp.Code)
	}
	if resp.Data.Status != "completed" {
		t.Fatalf("status = %s, want completed", resp.Data.Status)
	}
	if resp.Data.FileSize != int64(len(videoContent)) {
		t.Fatalf("fileSize = %d, want %d", resp.Data.FileSize, len(videoContent))
	}

	// Verify file on disk
	fi, err := os.Stat(resp.Data.FilePath)
	if err != nil {
		t.Fatalf("target file stat failed: %v", err)
	}
	if fi.Size() != int64(len(videoContent)) {
		t.Fatalf("saved file size = %d, want %d", fi.Size(), len(videoContent))
	}
	expectedDir := filepath.Join(tmpDir, "测试博主")
	if filepath.Dir(resp.Data.FilePath) != expectedDir {
		t.Fatalf("file dir = %s, want %s", filepath.Dir(resp.Data.FilePath), expectedDir)
	}
}

func TestGetDownloadStatusMissingID(t *testing.T) {
	service := NewSearchService(nil)
	req := httptest.NewRequest(http.MethodGet, "/api/channels/download/status", nil)
	w := httptest.NewRecorder()

	service.GetDownloadStatus(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}
