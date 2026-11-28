package httpapi

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"nusa/api/internal/game"
)

type Config struct{ Mode, Origin, Secret, SupabaseURL, SupabaseKey string }
type Server struct {
	Engine   *game.Engine
	Config   Config
	mu       sync.Mutex
	attempts map[string][]int64
}

func New(engine *game.Engine, c Config) (http.Handler, error) {
	if len(c.Secret) < 32 {
		return nil, fmt.Errorf("SESSION_SECRET must contain at least 32 characters")
	}
	if c.Mode != "development" && c.Mode != "production" {
		return nil, fmt.Errorf("invalid NUSA_MODE")
	}
	if c.Mode == "production" && (c.SupabaseURL == "" || c.SupabaseKey == "" || !strings.HasPrefix(c.Origin, "https://")) {
		return nil, fmt.Errorf("production requires Supabase and HTTPS APP_ORIGIN")
	}
	s := &Server{Engine: engine, Config: c, attempts: map[string][]int64{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		write(w, 200, map[string]string{"status": "ok", "mode": c.Mode})
	})
	mux.HandleFunc("GET /api/world", s.world)
	mux.HandleFunc("POST /api/session", s.session)
	mux.HandleFunc("DELETE /api/session", s.logout)
	mux.HandleFunc("POST /api/actions", s.action)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != "GET" && r.Header.Get("Origin") != c.Origin {
			write(w, 403, map[string]string{"error": "invalid_origin"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		defer func() {
			if p := recover(); p != nil {
				log.Printf("request panic: %T", p)
				write(w, 500, map[string]string{"error": "internal_error"})
			}
		}()
		mux.ServeHTTP(w, r)
	}), nil
}
func write(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func decode(r *http.Request, target any) error {
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return &game.Fault{Code: "invalid_request", Status: 400}
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return &game.Fault{Code: "invalid_request", Status: 400}
	}
	return nil
}
func problem(w http.ResponseWriter, err error) {
	var f *game.Fault
	if errors.As(err, &f) {
		write(w, f.Status, map[string]string{"error": f.Code})
		return
	}
	log.Printf("request failed: %T", err)
	write(w, 500, map[string]string{"error": "internal_error"})
}
func (s *Server) token(id string) string {
	lifetime := 7 * 24 * time.Hour
	if s.Config.Mode == "production" {
		lifetime = time.Hour
	}
	payload := id + "." + strconv.FormatInt(time.Now().Add(lifetime).Unix(), 10)
	mac := hmac.New(sha256.New, []byte(s.Config.Secret))
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
func (s *Server) user(r *http.Request) string {
	cookie, err := r.Cookie("nusa_session")
	if err != nil {
		return ""
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 3 {
		return ""
	}
	expiry, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || expiry < time.Now().Unix() {
		return ""
	}
	mac := hmac.New(sha256.New, []byte(s.Config.Secret))
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return ""
	}
	return parts[0]
}
func (s *Server) cookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: "nusa_session", Value: value, Path: "/", HttpOnly: true, Secure: s.Config.Mode == "production", SameSite: http.SameSiteStrictMode, MaxAge: maxAge})
}
func (s *Server) world(w http.ResponseWriter, r *http.Request) {
	world, err := s.Engine.Store.Read(r.Context())
	if err != nil {
		problem(w, err)
		return
	}
	write(w, 200, game.View(world, s.user(r), s.Engine.TickSeconds, s.Engine.Now(), s.Config.Mode))
}
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		RegionID    string `json:"regionId"`
		AccessToken string `json:"accessToken"`
	}
	if err := decode(r, &body); err != nil {
		problem(w, err)
		return
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !s.allow("session:"+host, 30, 60) {
		write(w, 429, map[string]string{"error": "rate_limited"})
		return
	}
	id := s.user(r)
	if s.Config.Mode == "production" {
		var err error
		id, err = s.verifySupabase(r.Context(), body.AccessToken)
		if err != nil {
			problem(w, err)
			return
		}
	} else if id == "" {
		id = game.ID()
	}
	if err := s.Engine.Join(r.Context(), id, body.Name, body.RegionID); err != nil {
		problem(w, err)
		return
	}
	lifetime := 7 * 24 * 3600
	if s.Config.Mode == "production" {
		lifetime = 3600
	}
	s.cookie(w, s.token(id), lifetime)
	write(w, 200, map[string]bool{"ok": true})
}
func (s *Server) verifySupabase(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", &game.Fault{Code: "unauthorized", Status: 401}
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(s.Config.SupabaseURL, "/")+"/auth/v1/user", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("apikey", s.Config.SupabaseKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", &game.Fault{Code: "unauthorized", Status: 401}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 65536))
	if err != nil {
		return "", err
	}
	var user struct {
		ID string `json:"id"`
	}
	if err = json.NewDecoder(bytes.NewReader(b)).Decode(&user); err != nil || user.ID == "" {
		return "", &game.Fault{Code: "unauthorized", Status: 401}
	}
	return user.ID, nil
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.cookie(w, "", -1)
	write(w, 200, map[string]bool{"ok": true})
}
func (s *Server) action(w http.ResponseWriter, r *http.Request) {
	id := s.user(r)
	if id == "" {
		write(w, 401, map[string]string{"error": "unauthorized"})
		return
	}
	if !s.allow(id, 60, 60) {
		write(w, 429, map[string]string{"error": "rate_limited"})
		return
	}
	var a game.Action
	if err := decode(r, &a); err != nil {
		problem(w, err)
		return
	}
	if err := s.Engine.Act(r.Context(), id, r.Header.Get("Idempotency-Key"), a); err != nil {
		problem(w, err)
		return
	}
	s.world(w, r)
}
func (s *Server) allow(key string, limit int, window int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Unix()
	timestamps := s.attempts[key]
	kept := timestamps[:0]
	for _, t := range timestamps {
		if now-t < window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= limit {
		s.attempts[key] = kept
		return false
	}
	s.attempts[key] = append(kept, now)
	if len(s.attempts) > 10000 {
		for k, v := range s.attempts {
			if len(v) == 0 || now-v[len(v)-1] > window {
				delete(s.attempts, k)
			}
		}
	}
	return true
}
