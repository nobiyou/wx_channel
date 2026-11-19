package liteapp

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
	"wx_channel/internal/database"
)

func TestPageSelectionResolvesFormatsAndCoverWithoutOverwritingBrowseSource(t *testing.T) {
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(t.TempDir(), "options.db")}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	const raw = `{"id":"18446744073709551615","contact":{"nickname":"作者"},"objectDesc":{"mediaType":4,"description":"标题","media":[{"url":"https://example.test/video?sign=a%2Fb","fullUrl":"https://example.test/original?sign=c%2Fd","thumbUrl":"https://example.test/cover.jpg","spec":[{"fileFormat":"xWT111","width":1080,"height":1920},{"fileFormat":"xWT98","width":720,"height":1280}]}]}}`
	store := NewStore()
	request := PageDownload{RecordID: "18446744073709551615", Raw: raw, FileFormat: "xWT98"}
	record, err := store.PrepareDownload(request, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if record.FileFormat != "xWT98" || record.Resolution != "720x1280" || record.VideoURL != "https://example.test/video?sign=a%2Fb" {
		t.Fatal("selected variant was not resolved from the page snapshot")
	}
	request.FileFormat = "original"
	original, err := store.PrepareDownload(request, time.Now())
	if err != nil || original.VideoURL != "https://example.test/original?sign=c%2Fd" {
		t.Fatal("explicit original source lost")
	}
	request.Action = "cover"
	request.FileFormat = ""
	cover, err := store.PrepareDownload(request, time.Now())
	if err != nil || cover.CoverURL != "https://example.test/cover.jpg" {
		t.Fatal("page cover lost")
	}
	for _, format := range []string{"xWT999", "../bad", "xWT98&token=wrong"} {
		request.Action = "video"
		request.FileFormat = format
		if _, err := store.PrepareDownload(request, time.Now()); err == nil {
			t.Fatal("unknown or unsafe format accepted")
		}
	}
	stored, err := database.NewBrowseHistoryRepository().GetByID(request.RecordID)
	if err != nil || stored.VideoURL != "https://example.test/video?sign=a%2Fb" || stored.FileFormat != "" {
		t.Fatal("one-off format selection changed the canonical browse source")
	}
	request.Raw = strings.Replace(raw, `"description":"标题"`, `"description":""`, 1)
	request.FileFormat = "xWT98"
	untitled, err := store.PrepareDownload(request, time.Now())
	if err != nil || untitled.Title != request.RecordID {
		t.Fatal("untitled page video lost the legacy ID filename fallback")
	}
	stored, err = database.NewBrowseHistoryRepository().GetByID(request.RecordID)
	if err != nil || stored.Title != "" {
		t.Fatal("download filename fallback leaked into browse metadata")
	}
}
