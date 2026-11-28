package security

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Principal struct {
	Subject, Actor, Issuer string
	Expires                time.Time
}
type principalKey struct{}
type traceKey struct{}

func WithTrace(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, traceKey{}, id)
}
func Trace(ctx context.Context) string { id, _ := ctx.Value(traceKey{}).(string); return id }

func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}
func Identity(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

type Policy struct {
	Production bool
	Origins    map[string]bool
}

func NewPolicy(mode, origins string) (*Policy, error) {
	if mode != "development" && mode != "test" && mode != "production" {
		return nil, fmt.Errorf("invalid NUSA_MODE")
	}
	p := &Policy{Production: mode == "production", Origins: map[string]bool{}}
	if origins == "" && !p.Production {
		origins = "http://127.0.0.1:3000,http://localhost:3000"
	}
	for _, v := range strings.Split(origins, ",") {
		v = strings.TrimSpace(v)
		u, e := url.Parse(v)
		if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" || (u.Scheme != "https" && (p.Production || u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1"))) {
			return nil, fmt.Errorf("ALLOWED_ORIGINS must contain exact permitted origins (HTTPS in production)")
		}
		p.Origins[v] = true
	}
	return p, nil
}
func (p *Policy) Allowed(r *http.Request) bool {
	if r.Header.Get("Origin") == "" {
		_, bearer := Identity(r.Context())
		return bearer
	}
	return p.Origins[r.Header.Get("Origin")]
}
