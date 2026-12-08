package bus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/moeidsaleem/preflight/apps/api/internal/platform/cloudevent"
)

const (
	StreamEvents = "PREFLIGHT"
	StreamDLQ    = "PREFLIGHT_DLQ"
)

// NATS is the JetStream bus. Events go to stream PREFLIGHT on subject
// preflight.<aggregate>.<verb>.<request id>: a subject per event type, and the request id as the
// ordering key. Each consumer is a durable pull consumer with MaxAckPending 1: events are handled one
// at a time in stream order, and retries happen in-process before the ack, so a failing event never
// lets a later event of the same request overtake it.
type NATS struct {
	*Runner
	conn *nats.Conn
	js   jetstream.JetStream
	ctxs []jetstream.ConsumeContext
	mu   sync.Mutex
	url  string
}

func NewNATS(url string, opt Options, natsOpts ...nats.Option) (*NATS, error) {
	n := &NATS{url: url}
	prev := opt.OnDeadLetter
	opt.OnDeadLetter = func(ctx context.Context, consumer string, ev cloudevent.Event, cause error, attempts int) {
		n.publishDLQ(ctx, consumer, ev, cause, attempts)
		if prev != nil {
			prev(ctx, consumer, ev, cause, attempts)
		}
	}
	n.Runner = NewRunner(opt)
	opts := append([]nats.Option{nats.Name("preflight"), nats.MaxReconnects(-1), nats.ReconnectWait(time.Second)}, natsOpts...)
	conn, err := nats.Connect(url, opts...)
	if err != nil {
		return nil, fmt.Errorf("connect nats: %w", err)
	}
	js, err := jetstream.New(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	n.conn, n.js = conn, js
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name: StreamEvents, Subjects: []string{"preflight.>"}, Storage: jetstream.FileStorage,
		Retention: jetstream.LimitsPolicy, MaxAge: 30 * 24 * time.Hour, Duplicates: 10 * time.Minute,
		Description: "Preflight domain events (CloudEvents)",
	}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ensure stream: %w", err)
	}
	if _, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name: StreamDLQ, Subjects: []string{"preflight_dlq.>"}, Storage: jetstream.FileStorage,
		MaxAge: 90 * 24 * time.Hour, Description: "Preflight dead-lettered events",
	}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("ensure dlq stream: %w", err)
	}
	return n, nil
}

func (n *NATS) Mode() string { return "nats" }

func (n *NATS) Ping(ctx context.Context) error {
	if !n.conn.IsConnected() {
		return errors.New("nats disconnected")
	}
	_, err := n.js.AccountInfo(ctx)
	return err
}

func (n *NATS) Close() {
	n.mu.Lock()
	for _, c := range n.ctxs {
		c.Stop()
	}
	n.mu.Unlock()
	_ = n.conn.Drain()
}

func (n *NATS) Publish(ctx context.Context, ev cloudevent.Event) error {
	body, err := ev.Marshal()
	if err != nil {
		return err
	}
	msg := &nats.Msg{Subject: cloudevent.NATSSubject(ev.Type, ev.Subject), Data: body, Header: nats.Header{}}
	msg.Header.Set(nats.MsgIdHdr, ev.ID) // JetStream de-duplicates relay retries inside the window
	msg.Header.Set("Content-Type", "application/cloudevents+json")
	if ev.Traceparent != "" {
		msg.Header.Set("traceparent", ev.Traceparent)
	}
	_, err = n.js.PublishMsg(ctx, msg)
	return err
}

func (n *NATS) publishDLQ(ctx context.Context, consumer string, ev cloudevent.Event, cause error, attempts int) {
	body, err := json.Marshal(map[string]any{"consumer": consumer, "error": cause.Error(), "attempts": attempts, "event": ev})
	if err != nil {
		return
	}
	pctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_, _ = n.js.Publish(pctx, "preflight_dlq."+consumer, body, jetstream.WithMsgID(consumer+"/"+ev.ID))
}

// Start creates the durable consumers and begins consuming. It returns once they are running.
func (n *NATS) Start(ctx context.Context) error {
	for _, c := range n.Consumers() {
		c := c
		filters := make([]string, 0, len(c.Types))
		for _, t := range c.Types {
			filters = append(filters, cloudevent.NATSFilter(t))
		}
		cons, err := n.js.CreateOrUpdateConsumer(ctx, StreamEvents, jetstream.ConsumerConfig{
			Durable: c.Name, FilterSubjects: filters, AckPolicy: jetstream.AckExplicitPolicy,
			DeliverPolicy: jetstream.DeliverAllPolicy, MaxAckPending: 1, AckWait: 2 * time.Minute,
			MaxDeliver: 20, Description: "preflight consumer " + c.Name,
		})
		if err != nil {
			return fmt.Errorf("consumer %s: %w", c.Name, err)
		}
		cc, err := cons.Consume(func(m jetstream.Msg) { n.handle(ctx, c, m) })
		if err != nil {
			return fmt.Errorf("consume %s: %w", c.Name, err)
		}
		n.mu.Lock()
		n.ctxs = append(n.ctxs, cc)
		n.mu.Unlock()
	}
	go func() { <-ctx.Done(); n.Close() }()
	return nil
}

func (n *NATS) handle(ctx context.Context, c Consumer, m jetstream.Msg) {
	ev, err := cloudevent.Unmarshal(m.Data())
	if err != nil {
		// Malformed envelope: nothing a retry can fix. Record and drop.
		n.opt.Logger.Error("malformed event dropped", "consumer", c.Name, "err", err.Error())
		_ = m.Term()
		return
	}
	// Keep the message alive while in-process retries sleep.
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(30 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				_ = m.InProgress()
			}
		}
	}()
	defer close(stop)
	if err := n.Execute(ctx, c, ev); err != nil {
		// Infrastructure error (db down, shutdown): ask for redelivery.
		_ = m.NakWithDelay(5 * time.Second)
		return
	}
	_ = m.Ack()
}

func (n *NATS) Deliver(ctx context.Context, consumer string, ev cloudevent.Event) error {
	c, ok := n.Consumer(consumer)
	if !ok {
		return fmt.Errorf("unknown consumer %q", consumer)
	}
	return n.executeStrict(ctx, c, ev)
}

// Pending is the number of events each durable consumer has not yet acknowledged (queue depth).
func (n *NATS) Pending(ctx context.Context) (map[string]int64, error) {
	out := map[string]int64{}
	for _, c := range n.Consumers() {
		cons, err := n.js.Consumer(ctx, StreamEvents, c.Name)
		if err != nil {
			continue
		}
		info, err := cons.Info(ctx)
		if err != nil {
			continue
		}
		out[c.Name] = int64(info.NumPending) + int64(info.NumAckPending)
	}
	return out, nil
}
