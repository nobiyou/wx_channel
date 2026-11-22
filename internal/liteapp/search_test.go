package liteapp

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSearchPrivatePipePreservesRequestAndCorrelatesResponse(t *testing.T) {
	bridge := New(Options{}, nil)
	commands := make(chan searchCommand, 8)
	bridge.search.start(func(value any) error { commands <- value.(searchCommand); return nil })
	bridge.search.health(1, 0, 0, 0)
	defer bridge.search.stop()
	const raw = `{"errCode":0,"data":{"objectList":[{"id":"18446744073709551615"}]}}`
	result := make(chan string, 1)
	go func() {
		value, err := bridge.Search(context.Background(), SearchRequest{Keyword: "测试视频", Type: 3, NextMarker: "cursor+/%"}, time.Second)
		if err != nil {
			result <- "error"
			return
		}
		result <- string(value)
	}()
	var command searchCommand
	select {
	case command = <-commands:
	case <-time.After(time.Second):
		t.Fatal("no private request")
	}
	if command.Keyword != "测试视频" || command.Type != 3 || command.NextMarker != "cursor+/%" || command.RequestID == "" || command.TimeoutMS <= 0 {
		t.Fatal("search request was changed")
	}
	bridge.search.complete("unknown", raw, "")
	body, _ := json.Marshal(map[string]any{"kind": "search_response", "request_id": command.RequestID, "raw": raw})
	if err := bridge.consume(strings.NewReader(string(body) + "\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-result:
		if got != raw {
			t.Fatal("response or uint64 ID changed")
		}
	case <-time.After(time.Second):
		t.Fatal("search response was not correlated")
	}
}

func TestSearchCancellationAndHelperLossReleasePendingCalls(t *testing.T) {
	for _, mode := range []string{"cancel", "detach"} {
		t.Run(mode, func(t *testing.T) {
			bridge := New(Options{}, nil)
			commands := make(chan searchCommand, 8)
			bridge.search.start(func(value any) error { commands <- value.(searchCommand); return nil })
			bridge.search.health(1, 0, 0, 0)
			defer bridge.search.stop()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			result := make(chan error, 1)
			go func() {
				_, err := bridge.Search(ctx, SearchRequest{Keyword: "测试", Type: 1}, time.Second)
				result <- err
			}()
			select {
			case <-commands:
			case <-time.After(time.Second):
				t.Fatal("call did not start")
			}
			if mode == "cancel" {
				cancel()
			} else {
				bridge.search.health(0, 0, 0, 0)
			}
			select {
			case err := <-result:
				if mode == "cancel" && !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
				if err == nil {
					t.Fatal("unavailable search succeeded")
				}
			case <-time.After(time.Second):
				t.Fatal("pending call leaked")
			}
			bridge.search.mu.Lock()
			count := len(bridge.search.pending)
			bridge.search.mu.Unlock()
			if count != 0 {
				t.Fatal("pending search survived cancellation")
			}
		})
	}
}

func TestSearchRejectsUnavailableAndInvalidRequests(t *testing.T) {
	bridge := New(Options{}, nil)
	if _, err := bridge.Search(context.Background(), SearchRequest{Keyword: "测试", Type: 1}, time.Second); !errors.Is(err, ErrSearchUnavailable) {
		t.Fatal("disabled search was callable")
	}
	bridge.search.start(func(any) error { t.Fatal("invalid request reached the helper"); return nil })
	bridge.search.health(1, 0, 0, 0)
	defer bridge.search.stop()
	for _, request := range []SearchRequest{{Keyword: "", Type: 1}, {Keyword: "x", Type: 2}, {Keyword: strings.Repeat("x", 101), Type: 3}, {Keyword: "x", Type: 1, NextMarker: strings.Repeat("x", 8193)}} {
		if _, err := bridge.Search(context.Background(), request, time.Second); err == nil {
			t.Fatal("invalid request accepted")
		}
	}
}

func TestSearchCancelledBeforeDeliveryNeverReturnsSuccess(t *testing.T) {
	bridge := New(Options{}, nil)
	defer bridge.search.stop()
	for attempt := 0; attempt < 64; attempt++ {
		ctx, cancel := context.WithCancel(context.Background())
		bridge.search.start(func(value any) error {
			command := value.(searchCommand)
			if command.Kind == "search_request" {
				cancel()
				bridge.search.complete(command.RequestID, `{"errCode":0}`, "")
			}
			return nil
		})
		bridge.search.health(1, 0, 0, 0)
		_, err := bridge.Search(ctx, SearchRequest{Keyword: "测试", Type: 3}, time.Second)
		cancel()
		if !errors.Is(err, context.Canceled) {
			t.Fatal("cancelled request returned a late success")
		}
	}
}

func TestSearchBoundsConcurrencyAndCorrelatesOutOfOrderResults(t *testing.T) {
	bridge := New(Options{}, nil)
	commands := make(chan searchCommand, 8)
	bridge.search.start(func(value any) error { commands <- value.(searchCommand); return nil })
	bridge.search.health(2, 0, 0, 0)
	defer bridge.search.stop()
	type outcome struct {
		keyword, raw string
		err          error
	}
	results := make(chan outcome, 8)
	requests := make([]searchCommand, 0, 8)
	for i := 0; i < 8; i++ {
		keyword := strings.Repeat("测", i+1)
		go func() {
			raw, err := bridge.Search(context.Background(), SearchRequest{Keyword: keyword, Type: 1}, 5*time.Second)
			results <- outcome{keyword, string(raw), err}
		}()
		select {
		case request := <-commands:
			requests = append(requests, request)
		case <-time.After(time.Second):
			t.Fatal("concurrent search did not start")
		}
	}
	if _, err := bridge.Search(context.Background(), SearchRequest{Keyword: "overflow", Type: 1}, time.Second); err == nil {
		t.Fatal("more than eight pending searches accepted")
	}
	for i := len(requests) - 1; i >= 0; i-- {
		raw, _ := json.Marshal(map[string]string{"keyword": requests[i].Keyword})
		bridge.search.complete(requests[i].RequestID, string(raw), "")
	}
	for range requests {
		select {
		case result := <-results:
			var response map[string]string
			if result.err != nil || json.Unmarshal([]byte(result.raw), &response) != nil || response["keyword"] != result.keyword {
				t.Fatal("concurrent search responses crossed requests")
			}
		case <-time.After(time.Second):
			t.Fatal("completed search leaked")
		}
	}
	bridge.search.mu.Lock()
	bridge.search.seen = time.Now().Add(-11 * time.Second)
	bridge.search.mu.Unlock()
	if ready, _ := bridge.search.available(callSearch); ready {
		t.Fatal("expired page health advertised readiness")
	}
	if _, err := bridge.Search(context.Background(), SearchRequest{Keyword: "stale", Type: 1}, time.Second); !errors.Is(err, ErrSearchUnavailable) {
		t.Fatal("stale page accepted a search")
	}
}

func TestUserPageAndFeedProfileUseDedicatedReadinessAndTransport(t *testing.T) {
	bridge := New(Options{}, nil)
	commands := make(chan searchCommand, 8)
	bridge.search.start(func(value any) error {
		cmd := value.(searchCommand)
		commands <- cmd
		if cmd.UserPage != nil {
			bridge.search.complete(cmd.RequestID, `{"errCode":0,"data":{"objectList":[{"id":"101"}]}}`, "")
		} else if cmd.FeedProfile != nil {
			bridge.search.complete(cmd.RequestID, `{"errCode":0,"data":{"object":{"id":"202"}}}`, "")
		}
		return nil
	})
	defer bridge.search.stop()

	// Initially unavailable
	if _, err := bridge.UserPage(context.Background(), UserPageRequest{Username: "user1"}, time.Second); !errors.Is(err, ErrUserPageUnavailable) {
		t.Fatalf("expected ErrUserPageUnavailable, got %v", err)
	}
	if _, err := bridge.FeedProfile(context.Background(), FeedProfileRequest{ObjectID: "202"}, time.Second); !errors.Is(err, ErrDetailUnavailable) {
		t.Fatalf("expected ErrDetailUnavailable, got %v", err)
	}

	// Make user page ready only
	bridge.search.health(0, 0, 1, 0)
	userRes, err := bridge.UserPage(context.Background(), UserPageRequest{Username: "user1", NextMarker: "next1"}, time.Second)
	if err != nil {
		t.Fatalf("UserPage failed: %v", err)
	}
	if !strings.Contains(string(userRes), `"101"`) {
		t.Fatalf("unexpected userRes: %s", string(userRes))
	}
	cmd := <-commands
	if cmd.UserPage == nil || cmd.UserPage.Username != "user1" || cmd.UserPage.NextMarker != "next1" {
		t.Fatalf("unexpected command: %+v", cmd)
	}

	// Make detail ready only
	bridge.search.health(0, 0, 0, 1)
	profileRes, err := bridge.FeedProfile(context.Background(), FeedProfileRequest{ObjectID: "202", NonceID: "nonce2"}, time.Second)
	if err != nil {
		t.Fatalf("FeedProfile failed: %v", err)
	}
	if !strings.Contains(string(profileRes), `"202"`) {
		t.Fatalf("unexpected profileRes: %s", string(profileRes))
	}
	cmd = <-commands
	if cmd.FeedProfile == nil || cmd.FeedProfile.ObjectID != "202" || cmd.FeedProfile.NonceID != "nonce2" {
		t.Fatalf("unexpected command: %+v", cmd)
	}
}
