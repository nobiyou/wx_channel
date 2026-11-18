package liteapp

import (
	"context"
	"sync"
	"time"
)

// pageDownloads owns click deduplication and bounded download work. API capture
// remains independent, so preloaded responses can never start this operation.
type pageDownloads struct {
	ctx      context.Context
	download func(context.Context, PageDownload) error
	reply    func(string, string)
	mu       sync.Mutex
	seen     map[string]string
	active   chan struct{}
	wg       sync.WaitGroup
}

func newPageDownloads(ctx context.Context, download func(context.Context, PageDownload) error, reply func(string, string)) *pageDownloads {
	return &pageDownloads{ctx: ctx, download: download, reply: reply, seen: make(map[string]string), active: make(chan struct{}, 1)}
}

func (d *pageDownloads) acknowledge(id, state string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if previous := d.seen[id]; state == "accepted" && previous != "" && previous != "accepted" {
		state = previous
	}
	d.seen[id] = state
	// Serialize state and writes together: a late receipt must not overwrite a
	// completion in either the request map or the private control pipe.
	d.reply(id, state)
}

func (d *pageDownloads) accept(request PageDownload) {
	if d.download == nil {
		return
	}
	d.mu.Lock()
	previous := d.seen[request.RequestID]
	if previous != "" {
		d.mu.Unlock()
		d.acknowledge(request.RequestID, previous)
		return
	}
	if len(d.seen) >= 4096 {
		d.reply(request.RequestID, "failed")
		d.mu.Unlock()
		return
	}
	d.seen[request.RequestID] = "accepted"
	d.mu.Unlock()
	select {
	case d.active <- struct{}{}:
		d.acknowledge(request.RequestID, "accepted")
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			defer func() { <-d.active }()
			ctx, cancel := context.WithTimeout(d.ctx, 10*time.Minute)
			defer cancel()
			state := "completed"
			if d.download(ctx, request) != nil {
				state = "failed"
			}
			d.acknowledge(request.RequestID, state)
		}()
	default:
		d.acknowledge(request.RequestID, "busy")
	}
}
