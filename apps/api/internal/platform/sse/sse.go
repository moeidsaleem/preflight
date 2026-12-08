// Package sse fans domain events out to browsers over Server-Sent Events, filtered per user by the same
// visibility rules the API enforces (a client never learns that a request it cannot see changed).
//
// Event names (OpenAPI /events/stream): request.changed, approval.assigned, notification.created.
// Data carries ids only; the web app invalidates the matching queries and refetches through the normal, authorised API.
package sse

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/bus"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
	"github.com/moeidsaleem/preflight/apps/api/internal/platform/ports"
)

type Visibility interface {
	CanSee(ctx context.Context, userID, requestID string) (bool, error)
}

type message struct {
	Name string
	Data []byte
}

type client struct {
	id     uint64
	userID string
	ch     chan message
}

// Hub tracks connected clients.
type Hub struct {
	Vis       Visibility
	Auth      ports.Auth
	Heartbeat time.Duration
	Log       *slog.Logger

	mu      sync.RWMutex
	clients map[uint64]*client
	next    atomic.Uint64
}

func NewHub(vis Visibility, auth ports.Auth) *Hub {
	return &Hub{Vis: vis, Auth: auth, Heartbeat: 20 * time.Second, clients: map[uint64]*client{}, Log: slog.Default()}
}

func (h *Hub) add(user string) *client {
	c := &client{id: h.next.Add(1), userID: user, ch: make(chan message, 64)}
	h.mu.Lock()
	h.clients[c.id] = c
	h.mu.Unlock()
	return c
}

func (h *Hub) remove(c *client) {
	h.mu.Lock()
	delete(h.clients, c.id)
	h.mu.Unlock()
}

// Connected is the number of open streams.
func (h *Hub) Connected() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

func (h *Hub) snapshot() []*client {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]*client, 0, len(h.clients))
	for _, c := range h.clients {
		out = append(out, c)
	}
	return out
}

func (c *client) send(m message) {
	select {
	case c.ch <- m:
	default: // slow consumer: drop; it refetches on the next event or reconnect
	}
}

// ToUser sends an event to one user's open streams.
func (h *Hub) ToUser(userID, name string, data any) {
	b, _ := json.Marshal(data)
	for _, c := range h.snapshot() {
		if c.userID == userID {
			c.send(message{name, b})
		}
	}
}

// RequestChanged sends request.changed to everyone allowed to see the request.
func (h *Hub) RequestChanged(ctx context.Context, requestID, eventType string) {
	b, _ := json.Marshal(map[string]string{"request_id": requestID, "type": eventType})
	checked := map[string]bool{}
	for _, c := range h.snapshot() {
		ok, seen := checked[c.userID]
		if !seen {
			var err error
			ok, err = h.Vis.CanSee(ctx, c.userID, requestID)
			if err != nil {
				h.Log.WarnContext(ctx, "sse visibility check failed", "err", err.Error())
				ok = false
			}
			checked[c.userID] = ok
		}
		if ok {
			c.send(message{"request.changed", b})
		}
	}
}

// Consumer is the "sse" bus consumer. NOTE: a durable consumer name is shared by every API instance, so with
// several instances behind one NATS an event reaches only one of them; Preflight runs one instance (see ASSUMPTIONS).
func (h *Hub) Consumer() bus.Consumer {
	return bus.Consumer{
		Name:  "sse",
		Types: append(append([]string{}, cloudevent.RequestEventTypes...), cloudevent.UserDeprovisioned),
		Handle: func(ctx context.Context, ev cloudevent.Event) error {
			if h.Connected() == 0 {
				return nil
			}
			switch ev.Type {
			case cloudevent.UserDeprovisioned:
				var p cloudevent.UserPayload
				if err := ev.Decode(&p); err == nil {
					for _, ho := range p.Handovers {
						h.ToUser(ho.NewApproverID, "approval.assigned", map[string]string{"request_id": ho.RequestID, "step_id": ho.StepID})
						h.RequestChanged(ctx, ho.RequestID, ev.Type)
					}
				}
			case cloudevent.StepActivated:
				var p cloudevent.StepPayload
				if err := ev.Decode(&p); err == nil {
					h.ToUser(p.ApproverID, "approval.assigned", map[string]string{"request_id": p.RequestID, "step_id": p.StepID})
				}
				h.RequestChanged(ctx, ev.Subject, ev.Type)
			default:
				h.RequestChanged(ctx, ev.Subject, ev.Type)
			}
			return nil
		},
	}
}

// Routes mounts GET /events/stream (and /events as an alias).
func (h *Hub) Routes(r fiber.Router) {
	r.Get("/events/stream", h.handle)
	r.Get("/events", h.handle)
}

func (h *Hub) handle(c fiber.Ctx) error {
	actor, ok := h.Auth(c)
	if !ok {
		return fiber.ErrUnauthorized
	}
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache, no-transform")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no") // Caddy and nginx: do not buffer the stream
	cl := h.add(actor.ID)
	return c.SendStreamWriter(func(w *bufio.Writer) {
		defer h.remove(cl)
		write := func(s string) bool {
			if _, err := w.WriteString(s); err != nil {
				return false
			}
			return w.Flush() == nil
		}
		if !write("retry: 3000\n: connected\n\n") {
			return
		}
		hb := time.NewTicker(h.Heartbeat)
		defer hb.Stop()
		var id uint64
		for {
			select {
			case m := <-cl.ch:
				id++
				if !write(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", id, m.Name, m.Data)) {
					return
				}
			case <-hb.C:
				if !write(": ping\n\n") {
					return
				}
			}
		}
	})
}
