package ops

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHTTPWorkerRejectsUntrustedCommandInputs(t *testing.T) {
	var calls atomic.Int32
	h := NewHTTPWorker(func(context.Context) error { calls.Add(1); return nil }, func(context.Context) error { return nil }, nil)
	for _, tc := range []struct {
		method, path, body, contentType, origin string
		status                                  int
	}{
		{"GET", "/run", "", "", "", 405},
		{"POST", "/run", "{}", "text/plain", "", 415},
		{"POST", "/run", "{}", "application/json", "https://nusa-staging.vercel.app", 403},
		{"POST", "/run", `{"job":"outbox"}`, "application/json", "", 400},
		{"POST", "/run", `{"at":"2100-01-01"}`, "application/json", "", 400},
		{"POST", "/run", "null", "application/json", "", 400},
		{"POST", "/run", "[]", "application/json", "", 400},
		{"POST", "/run", "{}{}", "application/json", "", 400},
		{"POST", "/run", "{" + strings.Repeat(" ", 1100) + "}", "application/json", "", 400},
		{"POST", "/v1/economy/work", "{}", "application/json", "", 404},
	} {
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", tc.contentType)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Fatalf("%s %s: got %d want %d", tc.method, tc.path, w.Code, tc.status)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("invalid input executed the scheduler")
	}
}

func TestHTTPWorkerWaitsForCompletionAndRejectsOverlap(t *testing.T) {
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	h := NewHTTPWorker(func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 111*time.Second {
			t.Error("worker deadline missing/unbounded")
		}
		close(started)
		<-release
		return nil
	}, func(context.Context) error { return nil }, nil)
	first := httptest.NewRecorder()
	request := func() *http.Request {
		r := httptest.NewRequest("POST", "/run", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json")
		return r
	}
	go func() { h.ServeHTTP(first, request()); close(finished) }()
	<-started
	select {
	case <-finished:
		t.Fatal("response completed before durable work")
	default:
	}
	other := httptest.NewRecorder()
	h.ServeHTTP(other, request())
	if other.Code != 409 || other.Header().Get("Retry-After") == "" {
		t.Fatal("overlapping work was not rejected")
	}
	close(release)
	<-finished
	if first.Code != 200 || !strings.Contains(first.Body.String(), "completed") {
		t.Fatal("work completion not reported")
	}
}

func TestHTTPWorkerFailureIsSanitizedAndReleasesExecution(t *testing.T) {
	var calls int
	var logs bytes.Buffer
	h := NewHTTPWorker(func(context.Context) error {
		calls++
		if calls == 1 {
			return errors.New("private-database-password")
		}
		return nil
	},
		func(context.Context) error { return nil }, slog.New(slog.NewJSONHandler(&logs, nil)))
	for _, status := range []int{503, 200} {
		r := httptest.NewRequest("POST", "/run", strings.NewReader("{}"))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "private, no-store" || strings.Contains(w.Body.String(), "password") {
			t.Fatal("unsafe or incorrect response")
		}
	}
	if strings.Contains(logs.String(), "private-database-password") {
		t.Fatal("driver details leaked to logs")
	}
}

func TestHTTPWorkerReadinessDoesNotRunJobs(t *testing.T) {
	var ran bool
	h := NewHTTPWorker(func(context.Context) error { ran = true; return nil }, func(context.Context) error { return errors.New("private-connectivity-detail") }, nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/health/ready", nil))
	if w.Code != 503 || ran || strings.Contains(w.Body.String(), "private-connectivity-detail") {
		t.Fatal("invalid readiness boundary")
	}
}
