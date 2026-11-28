package runtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecoveryCheckBoundsIdentityDisclosureAndRejectsMalformedInput(t *testing.T) {
	var lookups []string
	lookup := func(_ context.Context, email string) (bool, error) {
		lookups = append(lookups, email)
		return email == "registered@example.test", nil
	}
	allow := func(context.Context, string, int) (bool, error) { return true, nil }
	h := newRecoveryCheckHandler(lookup, allow)
	for _, tc := range []struct {
		body   string
		status int
		code   string
	}{
		{`{"email":" Registered@Example.Test "}`, 200, `"registered":true`},
		{`{"email":"unknown@example.test"}`, 404, `account_not_registered`},
		{`{"email":"Name <registered@example.test>"}`, 400, `invalid_email`},
		{`{"email":"not-an-email"}`, 400, `invalid_email`},
		{`{"email":"registered@example.test","redirect":"https://evil.example"}`, 400, `invalid_request`},
	} {
		r := httptest.NewRequest(http.MethodPost, "/v1/auth/recovery-check", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatalf("status %d body %s", w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "@") || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("identity data or cacheable eligibility response")
		}
	}
	if strings.Join(lookups, ",") != "registered@example.test,unknown@example.test" {
		t.Fatal("malformed requests reached identity lookup")
	}
}

func TestRecoveryCheckFailsClosedAndEnforcesLimitsBeforeLookup(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		limited, limitError, lookupError bool
		status                           int
	}{
		{"rate", true, false, false, 429},
		{"limit_store", false, true, false, 503},
		{"identity_store", false, false, true, 503},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lookups := 0
			h := newRecoveryCheckHandler(func(context.Context, string) (bool, error) {
				lookups++
				if tc.lookupError {
					return false, errors.New("private database metadata")
				}
				return true, nil
			}, func(context.Context, string, int) (bool, error) {
				if tc.limitError {
					return false, errors.New("private rate store metadata")
				}
				return !tc.limited, nil
			})
			r := httptest.NewRequest(http.MethodPost, "/v1/auth/recovery-check", strings.NewReader(`{"email":"registered@example.test"}`))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.status || strings.Contains(w.Body.String(), "private") {
				t.Fatalf("unexpected failure %d %s", w.Code, w.Body.String())
			}
			if (tc.limited || tc.limitError) && lookups != 0 {
				t.Fatal("limited request reached identity store")
			}
			if tc.limited && w.Header().Get("Retry-After") != "60" {
				t.Fatal("missing retry delay")
			}
		})
	}
}
