package senpai

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.sr.ht/~delthas/senpai/src/ui"
)

type responseBody struct {
	io.Reader
	closed bool
}

func (b *responseBody) Close() error { b.closed = true; return nil }

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUploadClosesEveryResponse(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusRequestEntityTooLarge, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			body := &responseBody{Reader: strings.NewReader("reply")}
			client := &http.Client{Transport: transportFunc(func(req *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: status, Body: body, Header: http.Header{"Location": {"https://files.example/file"}}, Request: req}, nil
			})}
			app := &App{}
			_, err := app.upload(t.Context(), client, "https://files.example", strings.NewReader("file"), -1, "", "")
			if (err == nil) != (status == http.StatusCreated) {
				t.Fatalf("status %d: %v", status, err)
			}
			if !body.closed {
				t.Fatal("response body was not closed")
			}
		})
	}
}

func TestImagePreviewResolvesRelativeURLs(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/page/index", http.StatusFound)
		case "/page/index":
			w.Header().Set("Content-Type", "text/html")
			if _, err := io.WriteString(w, `<meta property="og:image" content="../image.png"/>`); err != nil {
				t.Error(err)
			}
		case "/image.png":
			if _, err := w.Write(data.Bytes()); err != nil {
				t.Error(err)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	app := &App{win: &ui.UI{}}
	img, err := app.fetchImage(t.Context(), server.URL+"/start")
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 2 || img.Bounds().Dy() != 3 {
		t.Fatalf("wrong image: %v", img.Bounds())
	}
}

func TestImagePreviewRejectsErrorResponses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		if r.Method == "GET" {
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer server.Close()
	app := &App{win: &ui.UI{}}
	_, err := app.fetchImage(t.Context(), server.URL)
	if status, ok := errors.AsType[unexpectedHTTPStatus](err); !ok || int(status) != http.StatusForbidden {
		t.Fatalf("error response accepted: %v", err)
	}
}

func TestImagePreviewCancelsRequest(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	app := &App{}
	go func() {
		_, err := app.fetchImage(ctx, server.URL)
		result <- err
	}()

	select {
	case <-started:
	case err := <-result:
		t.Fatalf("preview completed before reaching the server: %v", err)
	case <-time.After(time.Second):
		t.Fatal("preview request did not reach the server")
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("preview returned %v after cancellation", err)
		}
	case <-time.After(time.Second):
		t.Fatal("preview request remained active after cancellation")
	}
}
