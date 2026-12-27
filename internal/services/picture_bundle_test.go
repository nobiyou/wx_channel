package services

import (
	"archive/zip"
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestDownloadPictureBundleCreatesZipWithImagesAndAudio(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/img1":
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2, 3})
		case "/img2":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 4, 5})
		case "/lp1":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write([]byte{0, 0, 0, 24, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0, 0, 2, 0})
		case "/bgm":
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-audio-payload"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	targetZip := filepath.Join(t.TempDir(), "bundle.zip")
	result, err := DownloadPictureBundle(context.Background(), PictureBundleRequest{
		ID:            "15072504235561392284",
		Title:         "图文标题",
		Author:        "小橙子听书",
		PictureURLs:   []string{server.URL + "/img1", server.URL + "/img2"},
		LivePhotos:    []LivePhotoAsset{{Index: 1, VideoURL: server.URL + "/lp1"}},
		MusicURL:      server.URL + "/bgm",
		MusicName:     "时光书屋62的背景声音",
		MusicSinger:   "时光书屋62",
		TargetZipPath: targetZip,
	})
	if err != nil {
		t.Fatalf("DownloadPictureBundle failed: %v", err)
	}
	if result.ImageCount != 2 || result.LivePhotoCount != 1 || !result.HasAudio || result.SizeBytes <= 0 {
		t.Fatalf("unexpected bundle result: %+v", result)
	}

	reader, err := zip.OpenReader(targetZip)
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	defer reader.Close()

	entries := map[string]bool{}
	for _, f := range reader.File {
		entries[f.Name] = true
	}
	for _, expected := range []string{
		"images/01.jpg",
		"images/02.png",
		"live_photos/01.mp4",
		"audio/时光书屋62的背景声音.mp3",
		"info.json",
	} {
		if !entries[expected] {
			t.Fatalf("missing zip entry %q in %v", expected, entries)
		}
	}
}
