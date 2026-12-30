package chclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	chshare "github.com/jpillora/chisel/share"
	"github.com/gorilla/websocket"
)

// silentWebSocketServer completes the WebSocket upgrade and then stops
// answering, like a server or proxy that goes silent before the SSH handshake.
func silentWebSocketServer(t *testing.T) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{
		Subprotocols: []string{chshare.ProtocolVersion},
	}
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		closed := make(chan struct{})
		go func() {
			defer close(closed)
			for {
				if _, _, err := conn.ReadMessage(); err != nil {
					return
				}
			}
		}()
		select {
		case <-stop:
		case <-closed:
		}
	}))
	t.Cleanup(func() {
		close(stop)
		server.Close()
	})
	return server
}

func TestSSHHandshakeTimeout(t *testing.T) {
	t.Setenv("CHISEL_SSH_TIMEOUT", "200ms")
	server := silentWebSocketServer(t)
	c, err := NewClient(&Config{Server: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := c.connectionOnce(context.Background()); err == nil {
		t.Fatal("expected the SSH handshake to fail when the server stays silent")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("SSH handshake took %s, want it bounded by SSH_TIMEOUT", elapsed)
	}
}

func TestSSHHandshakeContextCancellation(t *testing.T) {
	t.Setenv("CHISEL_SSH_TIMEOUT", "30s")
	server := silentWebSocketServer(t)
	c, err := NewClient(&Config{Server: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := c.connectionOnce(ctx); err == nil {
		t.Fatal("expected the SSH handshake to fail when the context is cancelled")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("cancelled SSH handshake took %s, want it to stop promptly", elapsed)
	}
}
