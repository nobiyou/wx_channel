package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wx_channel/internal/database"
	"wx_channel/internal/response"
	"wx_channel/internal/utils"
)

// ChannelDownloadRequest represents video download request from Hub / CreatorHub
type ChannelDownloadRequest struct {
	VideoID   string `json:"videoId"`
	NonceID   string `json:"nonceId"`
	Title     string `json:"title"`
	Author    string `json:"author"`
	VideoURL  string `json:"videoUrl"`
	Key       string `json:"key"`
	TargetDir string `json:"targetDir"`
	Force     bool   `json:"force"`
	Async     bool   `json:"async"`
}

// ChannelDownloadResponse represents the result of the video download & decryption
type ChannelDownloadResponse struct {
	VideoID     string `json:"videoId"`
	Title       string `json:"title"`
	Author      string `json:"author"`
	Status      string `json:"status"` // "completed" or "downloading"
	FilePath    string `json:"filePath"`
	FileSize    int64  `json:"fileSize"`
	IsDecrypted bool   `json:"isDecrypted"`
	Skipped     bool   `json:"skipped"`
}

// DownloadVideo handles POST /api/channels/download
func (s *SearchService) DownloadVideo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		response.ErrorWithStatus(w, http.StatusMethodNotAllowed, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req ChannelDownloadRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body: "+err.Error())
		return
	}

	req.VideoID = strings.TrimSpace(req.VideoID)
	req.Title = strings.TrimSpace(req.Title)
	req.Author = strings.TrimSpace(req.Author)
	req.VideoURL = strings.TrimSpace(req.VideoURL)
	req.Key = strings.TrimSpace(req.Key)

	if req.VideoID == "" && req.VideoURL == "" {
		response.Error(w, http.StatusBadRequest, "videoId or videoUrl is required")
		return
	}

	// If VideoURL or Key is missing, try to resolve from BrowseRecord
	if req.VideoURL == "" || req.Key == "" {
		if req.VideoID != "" {
			if repo := database.NewBrowseHistoryRepository(); repo != nil && database.GetDB() != nil {
				if browse, _ := repo.GetByID(req.VideoID); browse != nil {
					if req.VideoURL == "" {
						req.VideoURL = strings.TrimSpace(browse.VideoURL)
					}
					if req.Key == "" {
						req.Key = strings.TrimSpace(browse.DecryptKey)
					}
					if req.Title == "" {
						req.Title = browse.Title
					}
					if req.Author == "" {
						req.Author = browse.Author
					}
				}
			}
		}
	}

	if req.VideoURL == "" {
		response.Error(w, http.StatusBadRequest, "cannot resolve videoUrl for download")
		return
	}

	if req.Async {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
			defer cancel()
			_, _ = s.executeDownload(ctx, req)
		}()
		response.Success(w, ChannelDownloadResponse{
			VideoID: req.VideoID,
			Title:   req.Title,
			Author:  req.Author,
			Status:  "downloading",
		})
		return
	}

	res, err := s.executeDownload(r.Context(), req)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, res)
}

func (s *SearchService) executeDownload(ctx context.Context, req ChannelDownloadRequest) (*ChannelDownloadResponse, error) {
	baseDir := ""
	if strings.TrimSpace(req.TargetDir) != "" {
		baseDir = filepath.Clean(req.TargetDir)
	} else if s.resolveDownloadsDir != nil {
		dir, err := s.resolveDownloadsDir()
		if err == nil && dir != "" {
			baseDir = dir
		}
	}
	if baseDir == "" {
		baseDir = "downloads"
	}

	authorFolder := utils.CleanFolderName(req.Author)
	if authorFolder == "" {
		authorFolder = "未知作者"
	}
	saveDir := filepath.Join(baseDir, authorFolder)
	if err := os.MkdirAll(saveDir, 0755); err != nil {
		return nil, fmt.Errorf("create directory failed: %w", err)
	}

	title := utils.CleanFilename(req.Title)
	if title == "" {
		title = utils.CleanFilename(req.VideoID)
	}
	if title == "" {
		title = fmt.Sprintf("video_%d", time.Now().Unix())
	}
	finalPath := filepath.Join(saveDir, title+".mp4")

	if !req.Force {
		if fi, err := os.Stat(finalPath); err == nil && fi.Size() > 0 {
			return &ChannelDownloadResponse{
				VideoID:     req.VideoID,
				Title:       req.Title,
				Author:      req.Author,
				Status:      "completed",
				FilePath:    finalPath,
				FileSize:    fi.Size(),
				IsDecrypted: true,
				Skipped:     true,
			}, nil
		}
	}

	tmpPath := filepath.Join(saveDir, fmt.Sprintf(".tmp_%s_%d.mp4", utils.CleanFilename(req.VideoID), time.Now().UnixNano()))
	defer os.Remove(tmpPath)

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, req.VideoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("create download request failed: %w", err)
	}
	httpReq.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	httpReq.Header.Set("Origin", "https://channels.weixin.qq.com")
	httpReq.Header.Set("Referer", "https://channels.weixin.qq.com/")

	client := &http.Client{Timeout: 0}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("video download request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("video download HTTP %d", resp.StatusCode)
	}

	out, err := os.Create(tmpPath)
	if err != nil {
		return nil, fmt.Errorf("create temp video file failed: %w", err)
	}
	written, copyErr := io.Copy(out, resp.Body)
	out.Close()
	if copyErr != nil {
		return nil, fmt.Errorf("save video failed: %w", copyErr)
	}
	if written <= 0 {
		return nil, fmt.Errorf("downloaded empty video file")
	}

	needDecrypt := req.Key != ""
	if needDecrypt {
		if err := utils.DecryptFileInPlace(tmpPath, req.Key, "", 0); err != nil {
			return nil, fmt.Errorf("decrypt video failed: %w", err)
		}
	}

	targetPath, err := utils.MoveFileToAvailablePathWithSuffix(tmpPath, finalPath, ".mp4")
	if err != nil {
		return nil, fmt.Errorf("save final video file failed: %w", err)
	}

	fi, err := os.Stat(targetPath)
	actualSize := written
	if err == nil {
		actualSize = fi.Size()
	}

	// Update SQLite record if available
	if database.GetDB() != nil {
		rec := &database.DownloadRecord{
			ID:           req.VideoID,
			VideoID:      req.VideoID,
			Title:        req.Title,
			Author:       req.Author,
			FilePath:     targetPath,
			FileSize:     actualSize,
			Format:       "mp4",
			Status:       database.DownloadStatusCompleted,
			DownloadTime: time.Now(),
		}
		repo := database.NewDownloadRecordRepository()
		if repo != nil {
			_ = repo.Create(rec)
		}
	}

	// Broadcast WS event if hub is active
	if s.hub != nil {
		s.hub.BroadcastCommand("download_complete", map[string]interface{}{
			"videoId": req.VideoID,
			"title":   req.Title,
			"author":  req.Author,
			"path":    targetPath,
			"size":    actualSize,
		})
	}

	return &ChannelDownloadResponse{
		VideoID:     req.VideoID,
		Title:       req.Title,
		Author:      req.Author,
		Status:      "completed",
		FilePath:    targetPath,
		FileSize:    actualSize,
		IsDecrypted: needDecrypt,
		Skipped:     false,
	}, nil
}

// GetDownloadStatus handles GET /api/channels/download/status
func (s *SearchService) GetDownloadStatus(w http.ResponseWriter, r *http.Request) {
	videoID := strings.TrimSpace(r.URL.Query().Get("videoId"))
	if videoID == "" {
		videoID = strings.TrimSpace(r.URL.Query().Get("video_id"))
	}
	if videoID == "" {
		response.Error(w, http.StatusBadRequest, "videoId is required")
		return
	}

	if database.GetDB() == nil {
		response.Error(w, http.StatusServiceUnavailable, "database is unavailable")
		return
	}

	repo := database.NewDownloadRecordRepository()
	if repo == nil {
		response.Error(w, http.StatusServiceUnavailable, "download repository unavailable")
		return
	}

	rec, err := repo.GetByVideoID(videoID)
	if err != nil || rec == nil {
		response.ErrorWithStatus(w, http.StatusNotFound, http.StatusNotFound, "download record not found")
		return
	}

	response.Success(w, map[string]interface{}{
		"videoId":      rec.VideoID,
		"title":        rec.Title,
		"author":       rec.Author,
		"status":       rec.Status,
		"filePath":     rec.FilePath,
		"fileSize":     rec.FileSize,
		"downloadTime": rec.DownloadTime,
	})
}
