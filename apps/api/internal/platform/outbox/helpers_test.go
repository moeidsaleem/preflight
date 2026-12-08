package outbox_test

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"testing"
)

type pgxTx = pgx.Tx

func streamCount(t *testing.T, url, stream string) uint64 {
	nc, err := nats.Connect(url)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	js, _ := jetstream.New(nc)
	s, err := js.Stream(context.Background(), stream)
	if err != nil {
		return 0
	}
	info, _ := s.Info(context.Background())
	return info.State.Msgs
}
