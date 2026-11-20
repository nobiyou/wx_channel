package liteapp

import (
	"context"
	"fmt"
	"math"
	"time"

	"wx_channel/internal/utils"
)

// Supplied by the app after validating the page selection and resolving its
// format. It stays local to one operation and never enters a page receipt.
type DownloadLogInfo struct {
	Title  string
	Format string
}

func (info DownloadLogInfo) String() string {
	title, format := info.Title, info.Format
	if title == "" {
		title = "无标题"
	}
	if format == "" {
		format = "默认源"
	}
	return fmt.Sprintf("标题=%q | 格式=%q", activityLogText(title, 180), activityLogText(format, 64))
}

// DownloadProgress carries display-only numbers through the existing private
// receipt channel. 100% means bytes received; completion still owns file saving.
type DownloadProgress struct {
	Percentage float64 `json:"percentage"`
	Downloaded int64   `json:"downloaded"`
	Total      int64   `json:"total"`
	Speed      float64 `json:"speed"`
}

func (p DownloadProgress) valid() bool {
	return p.Downloaded >= 0 && p.Total >= 0 && p.Percentage >= 0 && p.Percentage <= 100 &&
		!math.IsNaN(p.Percentage) && p.Speed >= 0 && !math.IsInf(p.Speed, 0) && !math.IsNaN(p.Speed)
}

type downloadProgressTracker struct {
	sampleAt, sentAt, loggedAt time.Time
	sampled                    int64
	last, logged               DownloadProgress
}

func (t *downloadProgressTracker) update(downloaded, total int64, now time.Time) (DownloadProgress, bool) {
	if downloaded < 0 {
		return DownloadProgress{}, false
	}
	total = max(total, 0)
	if !t.sentAt.IsZero() && downloaded == t.last.Downloaded && total == t.last.Total && t.last.Speed == 0 {
		return DownloadProgress{}, false
	}
	if !t.sentAt.IsZero() && now.Sub(t.sentAt) < 300*time.Millisecond && total == t.last.Total && !(total > 0 && downloaded >= total) {
		return DownloadProgress{}, false
	}
	p := DownloadProgress{Downloaded: downloaded, Total: total}
	if total > 0 {
		p.Percentage = min(100, float64(downloaded)/float64(total)*100)
	}
	if elapsed := now.Sub(t.sampleAt).Seconds(); !t.sampleAt.IsZero() && elapsed > 0 && downloaded >= t.sampled {
		p.Speed = float64(downloaded-t.sampled) / elapsed
	}
	t.sampleAt, t.sentAt, t.sampled, t.last = now, now, downloaded, p
	return p, true
}

func (t *downloadProgressTracker) shouldLog(progress DownloadProgress, now time.Time) bool {
	if t.loggedAt.IsZero() || now.Sub(t.loggedAt) >= 5*time.Second || (progress.Percentage == 100 && t.logged.Percentage != 100) {
		t.loggedAt, t.logged = now, progress
		return true
	}
	return false
}

func (d *pageDownloads) progressCallback(ctx context.Context, request PageDownload) (func(float64, int64, int64), func(DownloadLogInfo)) {
	tracker := downloadProgressTracker{sampleAt: time.Now()}
	var info DownloadLogInfo
	onPrepared := func(prepared DownloadLogInfo) {
		d.mu.Lock()
		info = prepared
		d.mu.Unlock()
	}
	onProgress := func(_ float64, downloaded, total int64) {
		d.mu.Lock()
		if ctx.Err() != nil || d.seen[request.RequestID] != "accepted" {
			d.mu.Unlock()
			return
		}
		now := time.Now()
		progress, changed := tracker.update(downloaded, total, now)
		if !changed {
			d.mu.Unlock()
			return
		}
		if d.progress != nil {
			d.progress(request.RequestID, progress)
		}
		log := tracker.shouldLog(progress, now)
		label := info.String()
		d.mu.Unlock()
		if log {
			kind := "视频"
			if request.Action == "cover" {
				kind = "封面"
			}
			const mb = 1024 * 1024
			if progress.Total > 0 {
				utils.Info("[页面下载] 进度 | %s | %s | ID=%q | %.1f%% | %.2f/%.2f MB | %.2f MB/s",
					kind, label, request.RecordID, progress.Percentage, float64(progress.Downloaded)/mb, float64(progress.Total)/mb, progress.Speed/mb)
			} else {
				utils.Info("[页面下载] 进度 | %s | %s | ID=%q | 已下载 %.2f MB | 总大小未知 | %.2f MB/s",
					kind, label, request.RecordID, float64(progress.Downloaded)/mb, progress.Speed/mb)
			}
		}
	}
	return onProgress, onPrepared
}
