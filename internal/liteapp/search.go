package liteapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

var ErrSearchUnavailable = errors.New("LiteApp search is unavailable")

// SearchRequest retains the existing search scenes and encoded pagination
// cursor. The page's original finderSearch owns the upstream protocol.
type SearchRequest struct {
	Keyword    string `json:"keyword"`
	Type       int    `json:"type"`
	NextMarker string `json:"next_marker"`
}

type searchCommand struct {
	Kind      string `json:"kind"`
	RequestID string `json:"request_id"`
	SearchRequest
	TimeoutMS int64 `json:"timeout_ms,omitempty"`
}

type searchResult struct {
	raw json.RawMessage
	err error
}
type searchCalls struct {
	mu       sync.Mutex
	send     func(any) error
	pages    int
	seen     time.Time
	sequence atomic.Uint64
	pending  map[string]chan searchResult
}

func (s *searchCalls) start(send func(any) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send = send
	s.pending = make(map[string]chan searchResult)
}

func (s *searchCalls) stop() {
	s.health(0)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send = nil
}

func (s *searchCalls) health(pages int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages, s.seen = pages, time.Now()
	if pages == 0 {
		for id, pending := range s.pending {
			delete(s.pending, id)
			pending <- searchResult{err: ErrSearchUnavailable}
		}
	}
}

func (s *searchCalls) available() (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ready := s.send != nil && s.pages > 0 && time.Since(s.seen) < 10*time.Second
	if !ready {
		return false, 0
	}
	return true, s.pages
}

func (s *searchCalls) complete(id, raw, failure string) {
	s.mu.Lock()
	pending := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if pending == nil {
		return
	}
	result := searchResult{raw: json.RawMessage(raw)}
	if failure != "" || len(raw) > maxResponseBytes || !json.Valid([]byte(raw)) {
		result = searchResult{err: errors.New("LiteApp search request failed")}
	}
	pending <- result
}

func (b *Bridge) Search(ctx context.Context, request SearchRequest, timeout time.Duration) (json.RawMessage, error) {
	if request.Keyword == "" || utf8.RuneCountInString(request.Keyword) > 100 || len(request.NextMarker) > 8192 || (request.Type != 1 && request.Type != 3) {
		return nil, errors.New("invalid LiteApp search request")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 || timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s := b.search
	s.mu.Lock()
	if s.send == nil || s.pages == 0 || time.Since(s.seen) >= 10*time.Second {
		s.mu.Unlock()
		return nil, ErrSearchUnavailable
	}
	if len(s.pending) >= 8 {
		s.mu.Unlock()
		return nil, errors.New("LiteApp search is busy")
	}
	id := fmt.Sprintf("search-%d", s.sequence.Add(1))
	pending := make(chan searchResult, 1)
	s.pending[id] = pending
	send := s.send
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, id); s.mu.Unlock() }()
	deadline, _ := ctx.Deadline()
	command := searchCommand{Kind: "search_request", RequestID: id, SearchRequest: request, TimeoutMS: time.Until(deadline).Milliseconds()}
	if err := send(command); err != nil {
		return nil, errors.New("LiteApp search control pipe failed")
	}
	select {
	case result := <-pending:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return result.raw, result.err
	case <-ctx.Done():
		_ = send(searchCommand{Kind: "search_cancel", RequestID: id})
		return nil, ctx.Err()
	}
}
