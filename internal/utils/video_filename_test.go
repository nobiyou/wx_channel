package utils

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestVideoDownloadFilenamePreservesLegacyQualityRules(t *testing.T) {
	for _, tc := range []struct {
		name, title  string
		quality      VideoFilenameQuality
		want, suffix string
	}{
		{"dimensions take priority", "标题", VideoFilenameQuality{FileFormat: "hd", Width: 1080, Height: 1920, Resolution: "720p"}, "标题_hd_1080x1920.mp4", "_hd_1080x1920"},
		{"resolution normalized", "标题", VideoFilenameQuality{Resolution: "1080 × 1920"}, "标题_quality_1080x1920.mp4", "_quality_1080x1920"},
		{"existing suffix protected", "标题_hd_1080x1920.mp4", VideoFilenameQuality{FileFormat: "hd", Width: 1080, Height: 1920}, "标题_hd_1080x1920.mp4", "_hd_1080x1920"},
		{"no quality selected", "标题", VideoFilenameQuality{}, "标题.mp4", ""},
		{"decimal stays in title", "第3.0集", VideoFilenameQuality{FileFormat: "hd", Width: 720, Height: 1280}, "第3.0集_hd_720x1280.mp4", "_hd_720x1280"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name, suffix := BuildVideoDownloadFilename(VideoFilenameMeta{Title: tc.title, VideoID: "123"}, false, "", tc.quality)
			if name != tc.want || suffix != tc.suffix {
				t.Fatalf("got (%q, %q), want (%q, %q)", name, suffix, tc.want, tc.suffix)
			}
		})
	}
}

func TestVideoDownloadFilenameKeepsIDAndQualityWhenFittingLongTitle(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "作者")
	name, suffix := BuildVideoDownloadFilename(VideoFilenameMeta{Title: strings.Repeat("长标题", 100), VideoID: "video-123"}, true, "", VideoFilenameQuality{FileFormat: "xWT111", Width: 720, Height: 1280})
	if suffix != "_video-123_xWT111_720x1280" {
		t.Fatalf("required suffix = %q", suffix)
	}
	path := BuildDownloadFilePath(dir, name, suffix)
	if !strings.HasSuffix(path, suffix+".mp4") || UTF16Length(path) > MaxDownloadPathLengthUTF16 || len([]byte(filepath.Base(path))) > MaxDownloadFilenameLengthBytes {
		t.Fatalf("filename exceeded path budget or lost suffix: %q", path)
	}
}
