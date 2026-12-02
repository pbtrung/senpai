package main

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"git.sr.ht/~delthas/senpai/src/varlinkservice"
	"github.com/emersion/go-varlink"
)

type linkTestBackend struct{ links chan string }

func (b linkTestBackend) OpenLink(in *varlinkservice.OpenLinkIn) (*varlinkservice.OpenLinkOut, error) {
	b.links <- in.Link
	return &varlinkservice.OpenLinkOut{}, nil
}

func TestOpenLinkSkipsStaleSockets(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "0-stale.sock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("unix", filepath.Join(dir, "1-live.sock"))
	if err != nil {
		t.Fatal(err)
	}
	backend := linkTestBackend{links: make(chan string, 1)}
	server := varlink.NewServer()
	server.Handler = varlinkservice.Handler{Backend: backend}
	exited := make(chan error, 1)
	go func() { exited <- server.Serve(listener) }()
	t.Cleanup(func() {
		_ = listener.Close()
		if err := <-exited; !errors.Is(err, net.ErrClosed) {
			t.Errorf("varlink server: %v", err)
		}
	})
	const link = "ircs://example.com/test"
	ok, err := sendOpenLink(dir, link)
	if err != nil || !ok {
		t.Fatalf("live instance not reached: %v, %v", ok, err)
	}
	select {
	case got := <-backend.links:
		if got != link {
			t.Fatalf("wrong link: %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("live instance did not receive link")
	}
}
