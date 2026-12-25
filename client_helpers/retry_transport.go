package client_helpers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"golang.org/x/exp/slog"
)

const maxNetworkAttempts = 15

var networkRetryBackoff = []time.Duration{
	time.Second, 2 * time.Second,
	4 * time.Second, 4 * time.Second, 4 * time.Second, 4 * time.Second, 4 * time.Second,
	4 * time.Second, 4 * time.Second, 4 * time.Second, 4 * time.Second, 4 * time.Second,
	4 * time.Second, 4 * time.Second,
}

// RetryTransport retries TMS calls after connection reset, timeout, and similar transport errors.
type RetryTransport struct {
	Base   http.RoundTripper
	Logger *slog.Logger
}

func (t *RetryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	var lastResp *http.Response
	var lastErr error
	for attempt := 1; attempt <= maxNetworkAttempts; attempt++ {
		attemptReq, err := cloneRequest(req)
		if err != nil {
			return nil, err
		}
		resp, err := base.RoundTrip(attemptReq)
		if err == nil {
			raw, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if readErr == nil {
				resp.Body = io.NopCloser(bytes.NewReader(raw))
				return resp, nil
			}
			err = readErr
		}
		lastResp, lastErr = resp, err
		if attempt == maxNetworkAttempts || !isTransientNetErr(err) {
			return resp, err
		}
		if resp != nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		delay := networkRetryBackoff[attempt-1]
		if t.Logger != nil {
			t.Logger.Warn(fmt.Sprintf("TMS %s %s failed (attempt %d/%d): %v; retry in %s",
				req.Method, req.URL.Path, attempt, maxNetworkAttempts, err, delay))
		}
		time.Sleep(delay)
	}
	return lastResp, lastErr
}

func cloneRequest(req *http.Request) (*http.Request, error) {
	cloned := req.Clone(req.Context())
	if req.Body == nil || req.Body == http.NoBody {
		return cloned, nil
	}
	if req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		cloned.Body = body
		return cloned, nil
	}
	raw, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	if err != nil {
		return nil, err
	}
	req.Body = io.NopCloser(bytes.NewReader(raw))
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(raw)), nil
	}
	cloned.Body = io.NopCloser(bytes.NewReader(raw))
	cloned.GetBody = req.GetBody
	return cloned, nil
}

func isTransientNetErr(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "i/o timeout")
}
