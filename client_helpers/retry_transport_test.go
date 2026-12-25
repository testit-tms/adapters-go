package client_helpers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRetryTransportRetriesResetThenSucceeds(t *testing.T) {
	prev := networkRetryBackoff
	networkRetryBackoff = make([]time.Duration, len(prev))
	t.Cleanup(func() { networkRetryBackoff = prev })

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("hijack unsupported")
			}
			conn, _, err := hj.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			_ = conn.Close()
			return
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer srv.Close()

	client := &http.Client{Transport: &RetryTransport{Base: http.DefaultTransport}}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if calls != 3 {
		t.Fatalf("calls=%d", calls)
	}
}

func TestRetryTransportDoesNotRetryHTTPError(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	client := &http.Client{Transport: &RetryTransport{Base: http.DefaultTransport}}
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest || calls != 1 {
		t.Fatalf("status=%d calls=%d", resp.StatusCode, calls)
	}
}
