package liteapp

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wx_channel/internal/database"
)

func TestFinderPageURLKeepsObservedPathWithoutPrivateParameters(t *testing.T) {
	for _, appID := range []string{"wxalite28e098851253e34f4777f7ca024236fd", "wxaliteclient_v2-2026", "wxalitex"} {
		for _, page := range []string{"home", "feed", "profile", "s", "account/like"} {
			want := PageURL + "/a/finder/" + appID + "/pages/lite/" + page
			got, err := finderPageURL(want + "?session=private#private")
			if err != nil || got != want {
				t.Fatalf("source path changed: got=%q err=%v", got, err)
			}
		}
	}
}

func TestFinderPageURLRejectsUntrustedSources(t *testing.T) {
	path := "/a/finder/wxaliteclient_v2-2026/pages/lite/home"
	for _, raw := range []string{
		"", path, "http://liteapp.weixin.qq.com" + path,
		"https://liteapp.weixin.qq.com.evil.test" + path,
		"https://user:secret@liteapp.weixin.qq.com" + path,
		"https://liteapp.weixin.qq.com:444" + path,
		PageURL + strings.Replace(path, "/finder/", "/other/", 1),
		PageURL + strings.Replace(path, "wxaliteclient_v2-2026", "another-app", 1),
		PageURL + strings.Replace(path, "wxaliteclient_v2-2026", "wxalite", 1),
		PageURL + strings.Replace(path, "wxaliteclient_v2-2026", "wxalite"+strings.Repeat("a", 129), 1),
		PageURL + path + "/", PageURL + path + "/..", PageURL + path + "%2felsewhere",
		PageURL + path + strings.Repeat("/x", 1024),
	} {
		if got, err := finderPageURL(raw); err == nil || got != "" {
			t.Fatal("untrusted source accepted")
		}
	}
}

func TestPageDownloadSavesObservedSourceAndPreloadsPreserveIt(t *testing.T) {
	if err := database.Initialize(&database.Config{DBPath: filepath.Join(t.TempDir(), "source.db")}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	store, repo := NewStore(), database.NewBrowseHistoryRepository()
	request := PageDownload{RecordID: "18446744073709551615", Raw: feedResponse, SourceURL: "https://example.com/private"}
	if _, err := store.PrepareDownload(request, time.Now()); err == nil {
		t.Fatal("invalid source accepted")
	}
	if count, err := repo.Count(); err != nil || count != 0 {
		t.Fatal("invalid source mutated browse records")
	}
	// Older API captures used a guessed application base, without a page path.
	if _, err := store.Accept(feedResponse, time.Now()); err != nil {
		t.Fatal(err)
	}
	legacy, err := repo.GetByID(request.RecordID)
	if err != nil || legacy == nil {
		t.Fatal("initial capture missing")
	}
	legacy.PageURL = PageURL + "/a/finder/wxalitelegacy"
	if err := repo.Update(legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Accept(feedResponse, time.Now()); err != nil {
		t.Fatal(err)
	}
	legacy, err = repo.GetByID(request.RecordID)
	if err != nil || legacy == nil || legacy.PageURL != PageURL {
		t.Fatal("preloaded capture retained an unverified application base")
	}
	want := PageURL + "/a/finder/wxaliteclient_v2-2026/pages/lite/profile"
	request.SourceURL = want + "?session=private#private"
	if _, err := store.PrepareDownload(request, time.Now()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		record, err := repo.GetByID(request.RecordID)
		if err != nil || record == nil || record.PageURL != want {
			t.Fatal("observed source missing or overwritten by preloaded capture")
		}
		if _, err := store.Accept(feedResponse, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
}
