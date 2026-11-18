package websocket

import (
	"context"
	"sync"
	"time"

	json "github.com/json-iterator/go"
)

// RegisterLocalClient adds an application-owned transport to the same capability
// selection used by HTTP and MCP. It opens no listener or WebSocket connection.
func (h *Hub) RegisterLocalClient(name string, snapshot func() ClientStateBody, call func(context.Context, string, interface{}, time.Duration) (json.RawMessage, error)) func() {
	client := NewClient(nil, h)
	client.ID, client.RemoteAddr = name, name
	client.localSnapshot, client.localCall = snapshot, call
	client.refreshLocalState()
	h.mu.Lock()
	h.clients[client] = true
	h.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.clients, client)
			h.mu.Unlock()
			client.Close()
		})
	}
}

func (c *Client) refreshLocalState() {
	if c.localSnapshot != nil && !c.isClosed() {
		c.UpdateState(c.localSnapshot())
	}
}

func (c *Client) callLocal(ctx context.Context, key string, body interface{}, timeout time.Duration) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stop := context.AfterFunc(c.ctx, cancel)
	defer stop()
	return c.localCall(ctx, key, body, timeout)
}
