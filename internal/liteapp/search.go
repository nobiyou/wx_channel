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
	Comments  *CommentListRequest `json:"comments,omitempty"`
	TimeoutMS int64               `json:"timeout_ms,omitempty"`
}

func (c searchCommand) validRequest() bool {
	if c.Comments != nil {
		return c.Keyword == "" && c.Type == 0 && c.NextMarker == "" && c.Comments.valid()
	}
	return c.Keyword != "" && utf8.RuneCountInString(c.Keyword) <= 100 && len(c.NextMarker) <= 8192 && (c.Type == 1 || c.Type == 3)
}

type pendingPageCall struct {
	result   chan searchResult
	comments bool
}

type searchResult struct {
	raw json.RawMessage
	err error
}
type searchCalls struct {
	mu           sync.Mutex
	send         func(any) error
	pages        int
	commentPages int
	seen         time.Time
	sequence     atomic.Uint64
	pending      map[string]pendingPageCall
}

func (s *searchCalls) start(send func(any) error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send = send
	s.pending = make(map[string]pendingPageCall)
}

func (s *searchCalls) stop() {
	s.health(0, 0)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send = nil
}

func (s *searchCalls) health(pages, commentPages int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages, s.seen = pages, time.Now()
	s.commentPages = commentPages
	for id, pending := range s.pending {
		if (!pending.comments && pages == 0) || (pending.comments && commentPages == 0) {
			delete(s.pending, id)
			failure := ErrSearchUnavailable
			if pending.comments {
				failure = ErrCommentsUnavailable
			}
			pending.result <- searchResult{err: failure}
		}
	}
}

func (s *searchCalls) available(comments bool) (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pages := s.pages
	if comments {
		pages = s.commentPages
	}
	ready := s.send != nil && pages > 0 && time.Since(s.seen) < 10*time.Second
	if !ready {
		return false, 0
	}
	return true, pages
}

func (s *searchCalls) complete(id, raw, failure string) {
	s.mu.Lock()
	pending := s.pending[id]
	delete(s.pending, id)
	s.mu.Unlock()
	if pending.result == nil {
		return
	}
	result := searchResult{raw: json.RawMessage(raw)}
	if failure != "" || len(raw) > maxResponseBytes || !json.Valid([]byte(raw)) {
		result = searchResult{err: errors.New("LiteApp page API request failed")}
	}
	pending.result <- result
}

func (b *Bridge) Search(ctx context.Context, request SearchRequest, timeout time.Duration) (raw json.RawMessage, err error) {
	started := time.Now()
	defer func() { searchResultNotice(request, raw, err, time.Since(started)).write() }()
	command := searchCommand{SearchRequest: request}
	if !command.validRequest() {
		return nil, errors.New("invalid LiteApp search request")
	}
	return b.callPageAPI(ctx, command, timeout)
}

// Search and comments share the bounded, correlated private pipe. Only these
// typed read operations are admitted; no arbitrary JavaScript or URL is exposed.
func (b *Bridge) callPageAPI(ctx context.Context, command searchCommand, timeout time.Duration) (json.RawMessage, error) {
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
	pages, unavailable := s.pages, ErrSearchUnavailable
	if command.Comments != nil {
		pages, unavailable = s.commentPages, ErrCommentsUnavailable
	}
	if s.send == nil || pages == 0 || time.Since(s.seen) >= 10*time.Second {
		s.mu.Unlock()
		return nil, unavailable
	}
	if len(s.pending) >= 8 {
		s.mu.Unlock()
		return nil, errors.New("LiteApp page API is busy")
	}
	id := fmt.Sprintf("search-%d", s.sequence.Add(1))
	pending := make(chan searchResult, 1)
	s.pending[id] = pendingPageCall{pending, command.Comments != nil}
	send := s.send
	s.mu.Unlock()
	defer func() { s.mu.Lock(); delete(s.pending, id); s.mu.Unlock() }()
	deadline, _ := ctx.Deadline()
	command.Kind, command.RequestID, command.TimeoutMS = "search_request", id, time.Until(deadline).Milliseconds()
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
