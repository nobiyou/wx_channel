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
		if _, err := store.PrepareDownload(PageDownload{RecordID: input.id, Raw: input.raw}, time.Now()); err == nil {
			t.Fatal("unverified page selection accepted")
		}
	}
	if count, _ := database.NewBrowseHistoryRepository().Count(); count != 0 {
		t.Fatal("mismatched selection mutated browse records")
	}
	if _, err := store.PrepareDownload(PageDownload{RecordID: "18446744073709551615", Raw: feedResponse}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestPageDownloadProtocolIsSeparateFromPreloadedCapture(t *testing.T) {
	bridge := New(Options{}, func(string, time.Time) (int, error) { t.Fatal("page click entered preload handler"); return 0, nil })
	var selected PageDownload
	bridge.pageRequest = func(request PageDownload) { selected = request }
	if err := bridge.consume(strings.NewReader(`{"kind":"page_download","request_id":"page-1","record_id":"18446744073709551615","raw":"{}","source_url":"https://liteapp.weixin.qq.com/a/finder/wxaliteclient_v2-2026/pages/lite/home"}` + "\n")); err != nil {
		t.Fatal(err)
	}
	if selected.RecordID != "18446744073709551615" || selected.RequestID != "page-1" || selected.Raw != "{}" || selected.SourceURL != PageURL+"/a/finder/wxaliteclient_v2-2026/pages/lite/home" {
		t.Fatal("selected page envelope changed")
	}
	if bridge.Snapshot().Responses != 0 {
		t.Fatal("page click misreported as preloaded response")
	}
}

func TestPageDownloadCancelReleasesSlotAndNeverStartsAnUnknownRequest(t *testing.T) {
	started := make(chan PageDownload, 2)
	finished := make(chan string, 2)
	dispatcher := newPageDownloads(context.Background(), func(ctx context.Context, request PageDownload) error {
		started <- request
		<-ctx.Done()
		return ctx.Err()
	}, func(id, state string) {
		if state == "cancelled" {
			finished <- id
		}
	})
	dispatcher.accept(PageDownload{RequestID: "unknown", Cancel: true})
	dispatcher.accept(PageDownload{RequestID: "first", RecordID: "1", ForceRedownload: true})
	if request := <-started; !request.ForceRedownload {
		t.Fatal("force option lost")
	}
	dispatcher.accept(PageDownload{RequestID: "first", Cancel: true})
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("download context was not cancelled")
	}
	dispatcher.accept(PageDownload{RequestID: "second", RecordID: "2"})
	select {
	case request := <-started:
		if request.RequestID != "second" {
			t.Fatal("cancellation started work")
		}
	case <-time.After(time.Second):
		t.Fatal("completion did not release capacity")
	}
	dispatcher.accept(PageDownload{RequestID: "second", Cancel: true})
	dispatcher.wg.Wait()
}

func TestPageDownloadProtocolPreservesForceAndCancelOptions(t *testing.T) {
	bridge := New(Options{}, nil)
	var selected PageDownload
	bridge.pageRequest = func(request PageDownload) { selected = request }
	for _, raw := range []string{
		`{"kind":"page_download","request_id":"batch-1","record_id":"18446744073709551615","raw":"{}","force_redownload":true}`,
		`{"kind":"page_download","request_id":"batch-1","record_id":"18446744073709551615","raw":"","cancel":true}`,
	} {
		if err := bridge.consume(strings.NewReader(raw + "\n")); err != nil {
			t.Fatal(err)
		}
		if !selected.ForceRedownload && !selected.Cancel {
			t.Fatal("batch control options lost")
		}
	}
}

func TestPageDownloadProtocolPreservesMediaOptions(t *testing.T) {
	bridge := New(Options{}, nil)
	var selected PageDownload
	bridge.pageRequest = func(request PageDownload) { selected = request }
	for _, action := range []string{"video", "cover"} {
		raw := `{"kind":"page_download","request_id":"option-1","record_id":"18446744073709551615","raw":"{}","action":"` + action + `","file_format":"xWT98"}`
		if err := bridge.consume(strings.NewReader(raw)); err != nil {
			t.Fatal(err)
		}
		if selected.Action != action || selected.FileFormat != "xWT98" {
			t.Fatal("page media options were lost in the native bridge")
		}
	}
	if err := bridge.consume(strings.NewReader(`{"kind":"page_download","request_id":"bad","record_id":"1","action":"arbitrary"}`)); err == nil {
		t.Fatal("unknown media action accepted")
	}
}
