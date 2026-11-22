// Package realtime fans out Redis pub/sub events to WebSocket clients.
package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"
)

const Channel = "infra3d:live"

type Message struct {
	Type string `json:"type"`
	Data any    `json:"data"`
	TS   int64  `json:"ts"` // publish time (unix ms) — lets clients measure end-to-end latency
}

func Publish(ctx context.Context, rdb *redis.Client, typ string, data any) {
	b, err := json.Marshal(Message{Type: typ, Data: data, TS: time.Now().UnixMilli()})
	if err != nil {
		return
	}
	if err := rdb.Publish(ctx, Channel, b).Err(); err != nil {
		slog.Warn("publish failed", "err", err)
	}
}

type client struct {
	ch   chan []byte
	once sync.Once
}

func (c *client) close() { c.once.Do(func() { close(c.ch) }) }

type Hub struct {
	mu      sync.RWMutex
	clients map[*client]struct{}
	Dropped atomic.Int64
}

func NewHub() *Hub { return &Hub{clients: map[*client]struct{}{}} }

func (h *Hub) Count() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) Run(ctx context.Context, rdb *redis.Client) {
	for ctx.Err() == nil {
		sub := rdb.Subscribe(ctx, Channel)
		ch := sub.Channel(redis.WithChannelSize(4096))
		for msg := range ch {
			h.broadcast([]byte(msg.Payload))
		}
		sub.Close()
		time.Sleep(time.Second)
	}
}

func (h *Hub) broadcast(b []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.clients {
		select {
		case c.ch <- b:
		default:
			// slow consumer: disconnect instead of blocking everyone
			h.Dropped.Add(1)
			c.close()
		}
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil) // default: Origin must match Host
	if err != nil {
		return
	}
	conn.SetReadLimit(4096)
	c := &client{ch: make(chan []byte, 512)}
	h.mu.Lock()
	h.clients[c] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, c)
		h.mu.Unlock()
		c.close()
	}()

	ctx := conn.CloseRead(r.Context())
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			conn.Close(websocket.StatusNormalClosure, "")
			return
		case msg, ok := <-c.ch:
			if !ok {
				conn.Close(websocket.StatusPolicyViolation, "slow consumer")
				return
			}
			wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(wctx, websocket.MessageText, msg)
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
