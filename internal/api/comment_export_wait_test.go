package api

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestNativeCommentExportCancellationStopsUpstreamPagination(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	dir := t.TempDir()
	s := &SearchService{resolveDownloadsDir: func() (string, error) { return dir, nil }, callAPIContext: func(ctx context.Context, _ string, _ interface{}, _ time.Duration) ([]byte, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	}}
	defer func() { s.ensureCommentExportJobs().cancel() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := s.ExportFeedCommentsToFile(ctx, ExportFeedCommentsRequest{ObjectID: "1", NonceID: "nonce"})
		result <- err
	}()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("export did not reach upstream")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("native export did not cancel")
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("upstream request survived cancellation")
	}
}
