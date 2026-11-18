package liteapp

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"wx_channel/internal/database"
)

func TestPageDownloadsDeduplicateBoundConcurrencyAndRetainCompletion(t *testing.T) {
	var mu sync.Mutex
	var replies []string
	started, release := make(chan struct{}), make(chan struct{})
	calls := 0
	dispatcher := newPageDownloads(context.Background(), func(context.Context, PageDownload) error {
		calls++
		close(started)
		<-release
		return nil
	}, func(id, state string) { mu.Lock(); defer mu.Unlock(); replies = append(replies, id+":"+state) })
	request := PageDownload{RequestID: "page-1", RecordID: "18446744073709551615"}
	dispatcher.accept(request)
	<-started
	dispatcher.accept(request)
	dispatcher.accept(PageDownload{RequestID: "page-2"})
	close(release)
	dispatcher.wg.Wait()
	dispatcher.accept(request)
	dispatcher.acknowledge(request.RequestID, "accepted")
	if calls != 1 {
		t.Fatalf("duplicate download work: %d", calls)
	}
	joined := strings.Join(replies, ",")
	if !strings.Contains(joined, "page-2:busy") || replies[len(replies)-1] != "page-1:completed" {
		t.Fatalf("incorrect receipts: %s", joined)
	}
}

func TestSelectedPageFeedMustMatchBeforeSaving(t *testing.T) {
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(t.TempDir(), "selected.db")}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	store := NewStore()
	for _, input := range []struct{ id, raw string }{
		{"another-feed", feedResponse},
		{"18446744073709551615", `{"items":[` + strings.TrimPrefix(feedResponse, "{")},
	} {
		if err := store.PrepareDownload(input.id, input.raw, time.Now()); err == nil {
			t.Fatal("unverified page selection accepted")
		}
	}
	if count, _ := database.NewBrowseHistoryRepository().Count(); count != 0 {
		t.Fatal("mismatched selection mutated browse records")
	}
	if err := store.PrepareDownload("18446744073709551615", feedResponse, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestPageDownloadProtocolIsSeparateFromPreloadedCapture(t *testing.T) {
	bridge := New(Options{}, func(string, time.Time) (int, error) { t.Fatal("page click entered preload handler"); return 0, nil })
	var selected PageDownload
	bridge.pageRequest = func(request PageDownload) { selected = request }
	if err := bridge.consume(strings.NewReader(`{"kind":"page_download","request_id":"page-1","record_id":"18446744073709551615","raw":"{}"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	if selected.RecordID != "18446744073709551615" || selected.RequestID != "page-1" || selected.Raw != "{}" {
		t.Fatal("selected page envelope changed")
	}
	if bridge.Snapshot().Responses != 0 {
		t.Fatal("page click misreported as preloaded response")
	}
}
