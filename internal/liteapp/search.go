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

var (
	ErrSearchUnavailable   = errors.New("LiteApp search is unavailable")
	ErrUserPageUnavailable = errors.New("LiteApp user page is unavailable")
	ErrDetailUnavailable   = errors.New("LiteApp detail is unavailable")
)

// SearchRequest retains the existing search scenes and encoded pagination
// cursor. The page's original finderSearch owns the upstream protocol.
type SearchRequest struct {
	Keyword    string `json:"keyword"`
	Type       int    `json:"type"`
	NextMarker string `json:"next_marker"`
}

type UserPageRequest struct {
	Username   string `json:"username"`
	NextMarker string `json:"next_marker"`
}

func (r UserPageRequest) valid() bool {
	return r.Username != "" && utf8.RuneCountInString(r.Username) <= 100 && len(r.NextMarker) <= 8192
}

type FeedProfileRequest struct {
	ObjectID string `json:"object_id"`
	NonceID  string `json:"nonce_id"`
}

func (r *FeedProfileRequest) UnmarshalJSON(data []byte) error {
	type Alias FeedProfileRequest
	var aux struct {
		Alias
		AltObjectID string `json:"objectId"`
		AltNonceID  string `json:"nonceId"`
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	*r = FeedProfileRequest(aux.Alias)
	if r.ObjectID == "" {
		r.ObjectID = aux.AltObjectID
	}
	if r.NonceID == "" {
		r.NonceID = aux.AltNonceID
	}
	return nil
}

func (r FeedProfileRequest) valid() bool {
	return r.ObjectID != "" && len(r.ObjectID) <= 200 && len(r.NonceID) <= 512
}

type searchCommand struct {
	Kind        string              `json:"kind"`
	RequestID   string              `json:"request_id"`
	SearchRequest
	Comments    *CommentListRequest `json:"comments,omitempty"`
	UserPage    *UserPageRequest    `json:"user_page,omitempty"`
	FeedProfile *FeedProfileRequest `json:"feed_profile,omitempty"`
	TimeoutMS   int64               `json:"timeout_ms,omitempty"`
}

func (c searchCommand) validRequest() bool {
	if c.Comments != nil {
		return c.Keyword == "" && c.Type == 0 && c.NextMarker == "" && c.UserPage == nil && c.FeedProfile == nil && c.Comments.valid()
	}
	if c.UserPage != nil {
		return c.Keyword == "" && c.Type == 0 && c.NextMarker == "" && c.Comments == nil && c.FeedProfile == nil && c.UserPage.valid()
	}
	if c.FeedProfile != nil {
		return c.Keyword == "" && c.Type == 0 && c.NextMarker == "" && c.Comments == nil && c.UserPage == nil && c.FeedProfile.valid()
	}
	return c.Keyword != "" && utf8.RuneCountInString(c.Keyword) <= 100 && len(c.NextMarker) <= 8192 && (c.Type == 1 || c.Type == 3)
}

type callCategory int

const (
	callSearch callCategory = iota
	callComments
	callUserPage
	callDetail
)

type pendingPageCall struct {
	result   chan searchResult
	category callCategory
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
	userPages    int
	detailPages  int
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
	s.health(0, 0, 0, 0)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send = nil
}

func (s *searchCalls) health(pages, commentPages, userPages, detailPages int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pages, s.seen = pages, time.Now()
	s.commentPages = commentPages
	s.userPages = userPages
	s.detailPages = detailPages
	for id, pending := range s.pending {
		drop := false
		var failure error
		switch pending.category {
		case callComments:
			if commentPages == 0 {
				drop, failure = true, ErrCommentsUnavailable
			}
		case callUserPage:
			if userPages == 0 {
				drop, failure = true, ErrUserPageUnavailable
			}
		case callDetail:
			if detailPages == 0 {
				drop, failure = true, ErrDetailUnavailable
			}
		default:
			if pages == 0 {
				drop, failure = true, ErrSearchUnavailable
			}
		}
		if drop {
			delete(s.pending, id)
			pending.result <- searchResult{err: failure}
		}
	}
}

func (s *searchCalls) available(category callCategory) (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pages := s.pages
	switch category {
	case callComments:
		pages = s.commentPages
	case callUserPage:
		pages = s.userPages
	case callDetail:
		pages = s.detailPages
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

func (b *Bridge) UserPage(ctx context.Context, request UserPageRequest, timeout time.Duration) (json.RawMessage, error) {
	command := searchCommand{UserPage: &request}
	if !command.validRequest() {
		return nil, errors.New("invalid LiteApp user page request")
	}
	return b.callPageAPI(ctx, command, timeout)
}

func (b *Bridge) FeedProfile(ctx context.Context, request FeedProfileRequest, timeout time.Duration) (json.RawMessage, error) {
	command := searchCommand{FeedProfile: &request}
	if !command.validRequest() {
		return nil, errors.New("invalid LiteApp detail request")
	}
	return b.callPageAPI(ctx, command, timeout)
}

// Search, comments, user pages and details share the bounded, correlated private pipe. Only these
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
	category := callSearch
	if command.Comments != nil {
		pages, unavailable, category = s.commentPages, ErrCommentsUnavailable, callComments
	} else if command.UserPage != nil {
		pages, unavailable, category = s.userPages, ErrUserPageUnavailable, callUserPage
	} else if command.FeedProfile != nil {
		pages, unavailable, category = s.detailPages, ErrDetailUnavailable, callDetail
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
	s.pending[id] = pendingPageCall{pending, category}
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
