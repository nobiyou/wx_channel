package websocket

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	json "github.com/json-iterator/go"
)

func TestLocalClientUsesExistingSearchDispatchAndReadiness(t *testing.T) {
	hub := NewHub()
	var ready atomic.Bool
	ready.Store(true)
	var calls atomic.Int32
	remove := hub.RegisterLocalClient("liteapp", func() ClientStateBody {
		return ClientStateBody{APIReady: ready.Load(), Methods: map[string]bool{"finderSearch": true}}
	}, func(ctx context.Context, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
		calls.Add(1)
		request := body.(SearchContactBody)
		if key != "key:channels:contact_list" || request.Keyword != "测试账号" || request.Type != 1 || request.NextMarker != "cursor" {
			t.Error("search dispatch changed the existing request contract")
		}
		return json.RawMessage(`{"errCode":0,"data":{"infoList":[{"contact":{"username":"account-id","nickname":"测试账号"}}]}}`), nil
	})
	defer remove()
	if _, err := hub.GetClientForKey("key:channels:contact_list"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"key:channels:feed_list", "unsupported"} {
		if _, err := hub.GetClientForKey(key); !errors.Is(err, ErrNoReadyClient) {
			t.Fatal("local search advertised an unsupported API")
		}
	}
	result, err := hub.CallAPI("key:channels:contact_list", SearchContactBody{Keyword: "测试账号", Type: 1, NextMarker: "cursor"}, time.Second)
	if err != nil || !json.Valid(result) || calls.Load() != 1 {
		t.Fatalf("search failed: %v", err)
	}
	statuses := hub.ClientStatuses()
	if len(statuses) != 1 || !statuses[0].Fresh || !statuses[0].SupportsSearch {
		t.Fatal("local readiness is not visible to HTTP/MCP")
	}
	ready.Store(false)
	if _, err := hub.GetClientForKey("key:channels:contact_list"); !errors.Is(err, ErrNoReadyClient) {
		t.Fatal("unavailable native page was selected")
	}
	remove()
	if hub.ClientCount() != 0 {
		t.Fatal("local client survived removal")
	}
}

func TestLocalClientCancelsWorkOnTimeoutAndRemoval(t *testing.T) {
	for _, mode := range []string{"timeout", "remove"} {
		t.Run(mode, func(t *testing.T) {
			hub := NewHub()
			started := make(chan struct{})
			remove := hub.RegisterLocalClient("liteapp", func() ClientStateBody {
				return ClientStateBody{APIReady: true, Methods: map[string]bool{"finderSearch": true}}
			}, func(ctx context.Context, _ string, _ interface{}, _ time.Duration) (json.RawMessage, error) {
				close(started)
				<-ctx.Done()
				return nil, ctx.Err()
			})
			defer remove()
			result := make(chan error, 1)
			go func() {
				_, err := hub.CallAPI("key:channels:contact_list", SearchContactBody{}, 50*time.Millisecond)
				result <- err
			}()
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("call did not start")
			}
			if mode == "remove" {
				remove()
			}
			select {
			case err := <-result:
				if err == nil {
					t.Fatal("cancelled call succeeded")
				}
			case <-time.After(time.Second):
				t.Fatal("native call did not cancel")
			}
		})
	}
}

func TestLocalClientConcurrentRefreshKeepsHealthyTransportSelectable(t *testing.T) {
	hub := NewHub()
	remove := hub.RegisterLocalClient("liteapp", func() ClientStateBody {
		return ClientStateBody{APIReady: true, Methods: map[string]bool{"finderSearch": true}}
	}, func(context.Context, string, interface{}, time.Duration) (json.RawMessage, error) {
		return json.RawMessage(`{"errCode":0}`), nil
	})
	defer remove()
	var workers sync.WaitGroup
	var missed atomic.Int32
	for worker := 0; worker < 32; worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for attempt := 0; attempt < 200; attempt++ {
				if _, err := hub.GetClientForKey("key:channels:contact_list"); err != nil {
					missed.Add(1)
				}
				if !hub.ClientStatuses()[0].Fresh {
					missed.Add(1)
				}
			}
		}()
	}
	workers.Wait()
	if missed.Load() != 0 {
		t.Fatalf("healthy local transport became stale during %d concurrent reads", missed.Load())
	}
}
