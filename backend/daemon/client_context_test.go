package daemon

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func TestUploadInDriveContextClosesTheConnectionWhenCanceled(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	requestRead := make(chan struct{})
	serverSawClose := make(chan struct{})
	go func() {
		defer close(serverSawClose)
		reader := bufio.NewReader(serverConn)
		if _, err := reader.ReadBytes('\n'); err != nil {
			return
		}
		close(requestRead)
		// Like the daemon, wait for the client to go away without answering.
		_, _ = io.Copy(io.Discard, reader)
	}()
	t.Cleanup(func() { _ = serverConn.Close() })

	client := &Client{dial: func() (net.Conn, error) { return clientConn, nil }}
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := client.UploadInDriveContext(ctx, 7, "/tmp/file", "/", false, false, nil)
		result <- err
	}()
	select {
	case <-requestRead:
	case <-time.After(2 * time.Second):
		t.Fatal("upload request was not sent")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("upload error = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceled upload kept waiting for the daemon")
	}
	select {
	case <-serverSawClose:
	case <-time.After(2 * time.Second):
		t.Fatal("daemon side never saw the connection close, so it would not cancel the upload")
	}
}

func TestHandleConnReturnsOnShutdownWhileIdle(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() { _ = clientConn.Close() })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		(&Server{}).handleConn(ctx, serverConn)
	}()

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handleConn kept waiting on an idle client after shutdown")
	}
}
