package services

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wx_channel/internal/utils"
)

// LivePhotoAsset describes the motion video component of a live photo.
type LivePhotoAsset struct {
	Index     int    `json:"index"`
	VideoURL  string `json:"videoUrl"`
	DecodeKey string `json:"decodeKey,omitempty"`
}

// PictureBundleRequest describes the images, live photos, and optional background audio to bundle into a ZIP archive.
type PictureBundleRequest struct {
	ID            string
	Title         string
	Author        string
	PictureURLs   []string
	LivePhotos    []LivePhotoAsset
	MusicURL      string
	MusicName     string
	MusicSinger   string
	TargetZipPath string
	TempZipPath   string
	OnProgress    func(downloaded int64, total int64, percentage float64)
}

// PictureBundleResult summarizes the created ZIP archive.
type PictureBundleResult struct {
	ZipPath        string
	SizeBytes      int64
	ImageCount     int
	LivePhotoCount int
	HasAudio       bool
}

// DownloadPictureBundle downloads all images and optional audio into a single ZIP file.
func DownloadPictureBundle(ctx context.Context, req PictureBundleRequest) (PictureBundleResult, error) {
	if err := ctx.Err(); err != nil {
		return PictureBundleResult{}, err
	}
	if strings.TrimSpace(req.TargetZipPath) == "" {
		return PictureBundleResult{}, errors.New("target zip path is required")
	}

	validPictures := make([]string, 0, len(req.PictureURLs))
	for _, raw := range req.PictureURLs {
		trimmed := strings.TrimSpace(raw)
		if isSupportedMediaURL(trimmed) {
			validPictures = append(validPictures, trimmed)
		}
	}
	validLivePhotos := make([]LivePhotoAsset, 0, len(req.LivePhotos))
	for _, lp := range req.LivePhotos {
		trimmed := strings.TrimSpace(lp.VideoURL)
		if isSupportedMediaURL(trimmed) {
			validLivePhotos = append(validLivePhotos, LivePhotoAsset{
				Index:     lp.Index,
				VideoURL:  trimmed,
				DecodeKey: strings.TrimSpace(lp.DecodeKey),
			})
		}
	}
	musicURL := strings.TrimSpace(req.MusicURL)
	if !isSupportedMediaURL(musicURL) {
		musicURL = ""
	}
	if len(validPictures) == 0 && len(validLivePhotos) == 0 && musicURL == "" {
		return PictureBundleResult{}, errors.New("no valid picture, live photo, or audio URLs provided")
	}

	tmpPath := strings.TrimSpace(req.TempZipPath)
	if tmpPath == "" {
		tmpPath = req.TargetZipPath + ".tmp"
	}
	if err := os.MkdirAll(filepath.Dir(req.TargetZipPath), 0755); err != nil {
		return PictureBundleResult{}, fmt.Errorf("create target directory: %w", err)
	}
	_ = os.Remove(tmpPath)

	outFile, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return PictureBundleResult{}, fmt.Errorf("create temp zip file: %w", err)
	}
	cleanupTemp := true
	defer func() {
		if outFile != nil {
			_ = outFile.Close()
		}
		if cleanupTemp {
			_ = os.Remove(tmpPath)
		}
	}()

	archive := zip.NewWriter(outFile)
	client := &http.Client{Timeout: 60 * time.Second}

	totalSteps := len(validPictures) + len(validLivePhotos)
	if musicURL != "" {
		totalSteps++
	}
	var downloadedBytes int64
	completedSteps := 0
	reportStep := func() {
		if req.OnProgress == nil || totalSteps == 0 {
			return
		}
		pct := float64(completedSteps) / float64(totalSteps) * 100
		if pct > 99 {
			pct = 99
		}
		req.OnProgress(downloadedBytes, 0, pct)
	}

	digits := 2
	if len(validPictures) >= 100 {
		digits = 3
	}
	imageCount := 0
	for i, imgURL := range validPictures {
		if err := ctx.Err(); err != nil {
			return PictureBundleResult{}, err
		}
		data, contentType, err := fetchBundleAsset(ctx, client, imgURL)
		if err != nil {
			return PictureBundleResult{}, fmt.Errorf("download image %d: %w", i+1, err)
		}
		ext := detectImageExtension(contentType, data)
		entryName := fmt.Sprintf("images/%0*d%s", digits, i+1, ext)
		if err := writeZipEntry(archive, entryName, data); err != nil {
			return PictureBundleResult{}, fmt.Errorf("write zip image %d: %w", i+1, err)
		}
		downloadedBytes += int64(len(data))
		imageCount++
		completedSteps++
		reportStep()
	}

	livePhotoCount := 0
	for i, lp := range validLivePhotos {
		if err := ctx.Err(); err != nil {
			return PictureBundleResult{}, err
		}
		data, contentType, err := fetchBundleAsset(ctx, client, lp.VideoURL)
		if err != nil {
			utils.Warn("下载实况照片视频失败，继续打包其他内容 (index=%d): %v", lp.Index, err)
			completedSteps++
			reportStep()
			continue
		}
		if lp.DecodeKey != "" {
			if decrypted, decErr := utils.DecryptBytes(data, lp.DecodeKey); decErr == nil {
				data = decrypted
			} else {
				utils.Warn("解密实况照片视频失败，保留原始数据 (index=%d): %v", lp.Index, decErr)
			}
		}
		idx := lp.Index
		if idx <= 0 {
			idx = i + 1
		}
		ext := detectVideoExtension(contentType, data)
		entryName := fmt.Sprintf("live_photos/%0*d%s", digits, idx, ext)
		if err := writeZipEntry(archive, entryName, data); err != nil {
			return PictureBundleResult{}, fmt.Errorf("write zip live photo %d: %w", idx, err)
		}
		downloadedBytes += int64(len(data))
		livePhotoCount++
		completedSteps++
		reportStep()
	}

	hasAudio := false
	audioEntryName := ""
	if musicURL != "" {
		if err := ctx.Err(); err != nil {
			return PictureBundleResult{}, err
		}
		data, contentType, err := fetchBundleAsset(ctx, client, musicURL)
		if err != nil {
			utils.Warn("下载图文音频失败，继续打包图片: %v", err)
		} else if len(data) > 0 {
			ext := detectAudioExtension(contentType, data)
			audioName := utils.CleanFilenameForDownload(req.MusicName)
			if audioName == "" {
				audioName = "audio"
			}
			audioEntryName = fmt.Sprintf("audio/%s%s", audioName, ext)
			if err := writeZipEntry(archive, audioEntryName, data); err != nil {
				return PictureBundleResult{}, fmt.Errorf("write zip audio: %w", err)
			}
			downloadedBytes += int64(len(data))
			hasAudio = true
		}
		completedSteps++
		reportStep()
	}

	meta := map[string]any{
		"id":             req.ID,
		"title":          req.Title,
		"author":         req.Author,
		"imageCount":     imageCount,
		"livePhotoCount": livePhotoCount,
		"hasAudio":       hasAudio,
		"musicName":      req.MusicName,
		"musicSinger":    req.MusicSinger,
		"audioFile":      audioEntryName,
		"bundledAt":      time.Now().Format(time.RFC3339),
	}
	if metaBytes, err := json.MarshalIndent(meta, "", "  "); err == nil {
		_ = writeZipEntry(archive, "info.json", metaBytes)
	}

	if err := archive.Close(); err != nil {
		return PictureBundleResult{}, fmt.Errorf("finalize zip archive: %w", err)
	}
	if err := outFile.Close(); err != nil {
		return PictureBundleResult{}, fmt.Errorf("close temp zip file: %w", err)
	}
	outFile = nil

	if err := os.Rename(tmpPath, req.TargetZipPath); err != nil {
		return PictureBundleResult{}, fmt.Errorf("move zip to target path: %w", err)
	}
	cleanupTemp = false

	info, err := os.Stat(req.TargetZipPath)
	var sizeBytes int64
	if err == nil {
		sizeBytes = info.Size()
	}
	if req.OnProgress != nil {
		req.OnProgress(sizeBytes, sizeBytes, 100)
	}

	return PictureBundleResult{
		ZipPath:        req.TargetZipPath,
		SizeBytes:      sizeBytes,
		ImageCount:     imageCount,
		LivePhotoCount: livePhotoCount,
		HasAudio:       hasAudio,
	}, nil
}

func isSupportedMediaURL(raw string) bool {
	if raw == "" || len(raw) > 16384 {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return (parsed.Scheme == "https" || parsed.Scheme == "http") && parsed.Hostname() != "" && parsed.User == nil
}

func fetchBundleAsset(ctx context.Context, client *http.Client, targetURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://channels.weixin.qq.com/")

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	// Limit each asset to 64MB to avoid unbounded memory allocation.
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, "", err
	}
	return data, resp.Header.Get("Content-Type"), nil
}

func writeZipEntry(archive *zip.Writer, name string, data []byte) error {
	header := &zip.FileHeader{
		Name:   name,
		Method: zip.Deflate,
	}
	header.Modified = time.Now()
	writer, err := archive.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = writer.Write(data)
	return err
}

func detectImageExtension(contentType string, data []byte) string {
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "png"):
		return ".png"
	case strings.Contains(ct, "webp"):
		return ".webp"
	case strings.Contains(ct, "gif"):
		return ".gif"
	case strings.Contains(ct, "jpeg"), strings.Contains(ct, "jpg"):
		return ".jpg"
	}
	if len(data) >= 8 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' {
		return ".png"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return ".webp"
	}
	if len(data) >= 6 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a") {
		return ".gif"
	}
	return ".jpg"
}

func detectAudioExtension(contentType string, data []byte) string {
	ct := strings.ToLower(contentType)
	switch {
	case strings.Contains(ct, "mp4"), strings.Contains(ct, "m4a"), strings.Contains(ct, "aac"):
		return ".m4a"
	case strings.Contains(ct, "ogg"):
		return ".ogg"
	case strings.Contains(ct, "wav"):
		return ".wav"
	case strings.Contains(ct, "mpeg"), strings.Contains(ct, "mp3"):
		return ".mp3"
	}
	if len(data) >= 8 && string(data[4:8]) == "ftyp" {
		return ".m4a"
	}
	if len(data) >= 4 && string(data[:4]) == "OggS" {
		return ".ogg"
	}
	if len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WAVE" {
		return ".wav"
	}
	return ".mp3"
}

func detectVideoExtension(contentType string, data []byte) string {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "quicktime") {
		return ".mov"
	}
	if len(data) >= 12 && string(data[4:8]) == "ftyp" && string(data[8:12]) == "qt  " {
		return ".mov"
	}
	return ".mp4"
}
