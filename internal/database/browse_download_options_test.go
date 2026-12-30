package database

import (
	"testing"
	"time"
)

func TestBrowseDownloadOptionsRoundTripAndLegacy(t *testing.T) {
	defer setupTestDB(t)()
	repo := NewBrowseHistoryRepository()
	now := time.Now()
	legacy := &BrowseRecord{ID: "old", Title: "legacy", BrowseTime: now, Size: 94}
	if err := repo.Create(legacy); err != nil {
		t.Fatal(err)
	}
	// Simulate the default left by a migration for an old row.
	old, err := repo.GetByID("old")
	if err != nil || old == nil || len(old.DownloadOptions) != 0 || old.Size != 94 {
		t.Fatalf("legacy row changed: %+v %v", old, err)
	}
	record := &BrowseRecord{ID: "new", Title: "clip", BrowseTime: now, Size: 94,
		VideoURL: "https://example.test/base",
		DownloadOptions: BrowseDownloadOptions{
			{FileFormat: "original", VideoURL: "https://example.test/full", Size: 94},
			{FileFormat: "low", VideoURL: "https://example.test/base?X-snsvideoflag=low", Size: 11, Resolution: "720x1280"},
		},
	}
	if err := repo.Create(record); err != nil {
		t.Fatal(err)
	}
	assertRecord := func(got BrowseRecord) {
		t.Helper()
		if got.VideoURL != record.VideoURL || got.Size != 94 || len(got.DownloadOptions) != 2 || got.DownloadOptions[1] != record.DownloadOptions[1] {
			t.Fatalf("record or options lost: %+v", got)
		}
	}
	got, err := repo.GetByID("new")
	if err != nil || got == nil {
		t.Fatalf("GetByID: %+v %v", got, err)
	}
	assertRecord(*got)
	list, err := repo.List(&PaginationParams{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range list.Items {
		if item.ID == "new" {
			assertRecord(item)
		}
	}
	search, err := repo.Search("clip", &PaginationParams{Page: 1, PageSize: 10})
	if err != nil || len(search.Items) != 1 {
		t.Fatalf("search: %+v %v", search, err)
	}
	assertRecord(search.Items[0])
	record.DownloadOptions = nil
	if err := repo.Update(record); err != nil {
		t.Fatal(err)
	}
	got, err = repo.GetByID("new")
	if err != nil || got == nil || len(got.DownloadOptions) != 0 {
		t.Fatalf("stale choices persisted: %+v %v", got, err)
	}
}
