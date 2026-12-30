package tunnel

import (
	"context"
	"testing"
	"time"

	"github.com/jpillora/chisel/share/cio"
	"golang.org/x/crypto/ssh"
)

// TestGetSSHWaitsForReconnectAfterDisconnect verifies that when a connection
// ends, new tunnels wait for the next connection instead of immediately
// seeing no connection because the ended connection's context was cancelled.
func TestGetSSHWaitsForReconnectAfterDisconnect(t *testing.T) {
	tun := New(Config{Logger: cio.NewLogger("test"), Inbound: true})

	bind := func(ctx context.Context, c ssh.Conn) <-chan error {
		reqs := make(chan *ssh.Request)
		close(reqs)
		chans := make(chan ssh.NewChannel)
		close(chans)
		errCh := make(chan error, 1)
		go func() {
			errCh <- tun.BindSSH(ctx, c, reqs, chans)
		}()
		return errCh
	}

	//first connection
	conn1 := newMockSSHConn(false)
	ctx1, cancel1 := context.WithCancel(context.Background())
	err1 := bind(ctx1, conn1)
	readyCtx, readyCancel := context.WithTimeout(context.Background(), time.Second)
	defer readyCancel()
	if !tun.Ready(readyCtx) {
		t.Fatal("first connection was not reported ready")
	}
	//disconnect, then cancel the ended connection's context the way
	//connectionOnce does when it returns, and wait for BindSSH to finish
	conn1.Close()
	select {
	case <-err1:
	case <-time.After(time.Second):
		t.Fatal("BindSSH did not return after the connection closed")
	}
	cancel1()
	//let the connection context watcher finish before probing getSSH
	time.Sleep(20 * time.Millisecond)

	//no active connection: getSSH must wait for the next one rather than
	//returning nil right away
	resultCh := make(chan ssh.Conn, 1)
	go func() {
		resultCh <- tun.getSSH(context.Background())
	}()
	select {
	case c := <-resultCh:
		t.Fatalf("getSSH returned while disconnected: %v", c)
	case <-time.After(120 * time.Millisecond):
	}

	//a new connection must unblock the waiter
	conn2 := newMockSSHConn(false)
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	_ = bind(ctx2, conn2)
	select {
	case got := <-resultCh:
		if got != conn2 {
			t.Fatalf("getSSH returned %v, want the second connection", got)
		}
	case <-time.After(time.Second):
		t.Fatal("getSSH did not return after the second connection was bound")
	}
}
