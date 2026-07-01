package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatestPrefersHighestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/github.com/example/lib/@v/list":
			w.Write([]byte("v1.0.0\nv1.3.0\nv1.2.0\nv1.4.0-rc1\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	got, err := New(srv.URL, srv.Client()).Latest(context.Background(), "github.com/example/lib")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if got != "v1.3.0" {
		t.Errorf("Latest = %q, want v1.3.0", got)
	}
}

func TestLatestFallsBackToPrerelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/github.com/example/lib/@v/list" {
			w.Write([]byte("v0.1.0-alpha\nv0.1.0-beta\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	got, err := New(srv.URL, srv.Client()).Latest(context.Background(), "github.com/example/lib")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if got != "v0.1.0-beta" {
		t.Errorf("Latest = %q, want v0.1.0-beta", got)
	}
}

func TestLatestFallsBackToLatestEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/github.com/example/untagged/@v/list":
			w.Write([]byte("\n")) // no tagged versions
		case "/github.com/example/untagged/@latest":
			w.Write([]byte(`{"Version":"v0.0.0-20230101000000-abcdef123456","Time":"2023-01-01T00:00:00Z"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	got, err := New(srv.URL, srv.Client()).Latest(context.Background(), "github.com/example/untagged")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if got != "v0.0.0-20230101000000-abcdef123456" {
		t.Errorf("Latest = %q", got)
	}
}

func TestLatestEscapesUppercasePaths(t *testing.T) {
	var requested string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = r.URL.Path
		w.Write([]byte("v1.0.0\n"))
	}))
	defer srv.Close()

	// Uppercase must be escaped as "!<lower>" per the proxy protocol.
	_, err := New(srv.URL, srv.Client()).Latest(context.Background(), "github.com/Azure/go-autorest")
	if err != nil {
		t.Fatalf("Latest: %v", err)
	}
	if want := "/github.com/!azure/go-autorest/@v/list"; requested != want {
		t.Errorf("requested path = %q, want %q", requested, want)
	}
}

func TestLatestNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer srv.Close()

	_, err := New(srv.URL, srv.Client()).Latest(context.Background(), "github.com/example/missing")
	if err == nil {
		t.Fatal("expected an error for an unknown module")
	}
}
