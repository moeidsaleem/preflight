package mcp

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The whole flow again, through Fiber's net/http adaptor, as it runs in the real binary.
func TestThroughFiber(t *testing.T) {
	f := newFake()
	users := map[string]Principal{"tok-daniel": {UserID: "daniel", DisplayName: "Daniel"}}
	srv := New(Config{Backend: f, Authenticator: fakeAuth{users}, Signer: NewSigner([]byte("0123456789abcdef0123456789abcdef")),
		ResourceURL: "http://localhost/mcp", Issuer: "http://issuer"})
	app := fiber.New()
	Mount(app, srv)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(ln, fiber.ListenConfig{DisableStartupMessage: true}) }()
	t.Cleanup(func() { _ = app.Shutdown() })

	url := "http://" + ln.Addr().String()
	resp, err := http.Post(url+"/mcp", "application/json", nil)
	if err != nil || resp.StatusCode != 401 {
		t.Fatalf("unauthenticated: %v %v", err, resp)
	}
	_ = resp.Body.Close()

	cs, err := sdk.NewClient(&sdk.Implementation{Name: "fiber-test", Version: "1"}, nil).Connect(context.Background(),
		&sdk.StreamableClientTransport{Endpoint: url + "/mcp", HTTPClient: &http.Client{Transport: bearer{"tok-daniel"}, Timeout: 10 * time.Second}, MaxRetries: -1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	pv, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "approve", Arguments: map[string]any{"request_id": "r1"}})
	if err != nil || pv.IsError {
		t.Fatalf("preview: %v %+v", err, pv)
	}
	tok := pv.StructuredContent.(map[string]any)["confirm_token"].(string)
	done, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: "approve", Arguments: map[string]any{"request_id": "r1", "confirm_token": tok}})
	if err != nil || done.IsError || f.reqs["r1"].Status != "approved" {
		t.Fatalf("confirm: %v %+v status=%s", err, done, f.reqs["r1"].Status)
	}
	md, err := http.Get(url + "/.well-known/oauth-protected-resource")
	if err != nil || md.StatusCode != 200 {
		t.Fatalf("metadata: %v", err)
	}
	_ = md.Body.Close()
}
