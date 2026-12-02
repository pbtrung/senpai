package main

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"git.sr.ht/~delthas/senpai/src/varlinkservice"
	"github.com/emersion/go-varlink"
	"golang.org/x/net/netutil"
)

func sendOpenLink(socketDir string, link string) (ok bool, err error) {
	es, err := os.ReadDir(socketDir)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var lastErr error
	for _, e := range es {
		if filepath.Ext(e.Name()) != ".sock" {
			continue
		}
		conn, err := net.DialTimeout("unix", filepath.Join(socketDir, e.Name()), time.Second)
		if err != nil {
			lastErr = err
			continue
		}
		if err := conn.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
			_ = conn.Close()
			lastErr = err
			continue
		}
		c := varlinkservice.Client{Client: varlink.NewClient(conn)}
		_, err = c.OpenLink(&varlinkservice.OpenLinkIn{Link: link})
		_ = c.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return true, nil
	}
	return false, lastErr
}

func listenVarlink(socketPath string, backend varlinkservice.Backend) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(socketPath), 0700); err != nil {
		return nil, err
	}
	if err := os.Remove(socketPath); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	l, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, err
	}
	listener := netutil.LimitListener(l, 16)
	server := varlink.NewServer()
	server.Handler = varlinkservice.Handler{
		Backend: backend,
	}
	go func() {
		if err := server.Serve(listener); !errors.Is(err, net.ErrClosed) {
			fmt.Fprintf(os.Stderr, "failed to serve varlink server: %v\n", err)
		}
	}()
	return listener, nil
}
