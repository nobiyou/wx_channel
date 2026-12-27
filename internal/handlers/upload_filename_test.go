package handlers

import (
	"encoding/json"
	"testing"
	"time"

	"wx_channel/internal/utils"
)

func TestParseFlexibleCreateTime(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		wantZero bool
		wantUnix int64
	}{
		{name: "empty", raw: ``, wantZero: true},
		{name: "null", raw: `null`, wantZero: true},
		{name: "zero number", raw: `0`, wantZero: true},
		{name: "zero string", raw: `"0"`, wantZero: true},
		{name: "empty string", raw: `""`, wantZero: true},
		{name: "unix seconds number", raw: `1700000000`, wantUnix: 1700000000},
		{name: "unix seconds string", raw: `"1700000000"`, wantUnix: 1700000000},
		{name: "unix millis number", raw: `1700000000123`, wantUnix: 1700000000},
		{name: "unix millis string", raw: `"1700000000123"`, wantUnix: 1700000000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseFlexibleCreateTime(json.RawMessage(tc.raw))
			if tc.wantZero {
				if !got.IsZero() {
					t.Fatalf("expected zero time, got %v", got)
				}
				return
			}
			if got.Unix() != tc.wantUnix {
				t.Fatalf("expected unix %d, got %d (%v)", tc.wantUnix, got.Unix(), got)
			}
		})
	}

	formatted := parseFlexibleCreateTime(json.RawMessage(`"2026-12-27 09:30:00"`))
	if formatted.IsZero() || formatted.Format("2006-01-02") != "2026-12-27" {
		t.Fatalf("expected parsed date 2026-12-27, got %v", formatted)
	}
}

func TestBuildVideoDownloadFilename_WithTemplateAndCreateTime(t *testing.T) {
	ts := parseFlexibleCreateTime(json.RawMessage(`1700000000`))
	expectedDate := ts.Format("2006-01-02")

	got, _ := utils.BuildVideoDownloadFilename(utils.VideoFilenameMeta{
		Author:     "测试作者",
		Title:      "测试视频",
		VideoID:    "vid123",
		CreateTime: ts,
		Duration:   65 * time.Second,
		SizeBytes:  2048,
	}, false, "{date}_{author}_{title}", utils.VideoFilenameQuality{})

	want := expectedDate + "_测试作者_测试视频.mp4"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}
