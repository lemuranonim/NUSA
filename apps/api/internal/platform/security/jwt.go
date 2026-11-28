package security

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"
)

var ErrToken = errors.New("invalid_access_token")
var ErrAuthUnavailable = errors.New("authentication_unavailable")

func PublishableKey(raw string) bool {
	if strings.HasPrefix(raw, "sb_publishable_") && len(raw) > 20 {
		return true
	}
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(raw, claims); err != nil {
		return false
	}
	return claims["role"] == "anon"
}

type Claims struct {
	jwt.RegisteredClaims
	Role string `json:"role"`
}
type Verifier struct {
	URL, PublishableKey string
	Client              *http.Client
	Now                 func() time.Time
	mu                  sync.Mutex
	keys                map[string]any
	fetched             time.Time
}

func (v *Verifier) clock() time.Time {
	if v.Now != nil {
		return v.Now()
	}
	return time.Now()
}
func (v *Verifier) client() *http.Client {
	if v.Client != nil {
		return v.Client
	}
	return &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func ValidUUID(s string) bool {
	var u pgtype.UUID
	return len(s) == 36 && u.Scan(s) == nil && u.Valid && s != "00000000-0000-0000-0000-000000000000"
}
func (v *Verifier) options() []jwt.ParserOption {
	return []jwt.ParserOption{jwt.WithIssuer(strings.TrimRight(v.URL, "/") + "/auth/v1"), jwt.WithAudience("authenticated"), jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithTimeFunc(v.clock), jwt.WithValidMethods([]string{"RS256", "ES256", "EdDSA"})}
}
func (v *Verifier) Verify(ctx context.Context, raw string) (Principal, error) {
	if v.URL == "" || len(raw) > 16384 || len(raw) < 20 {
		return Principal{}, ErrToken
	}
	claims := &Claims{}
	// ParseUnverified is used solely to select the verification mechanism. No
	// claim is trusted until asymmetric verification or Auth getUser succeeds.
	token, _, err := jwt.NewParser().ParseUnverified(raw, claims)
	if err != nil {
		return Principal{}, ErrToken
	}
	if token.Method.Alg() == "HS256" {
		if v.PublishableKey == "" {
			return Principal{}, ErrToken
		}
		req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(v.URL, "/")+"/auth/v1/user", nil)
		if err != nil {
			return Principal{}, ErrToken
		}
		req.Header.Set("apikey", v.PublishableKey)
		req.Header.Set("Authorization", "Bearer "+raw)
		res, err := v.client().Do(req)
		if err != nil {
			return Principal{}, ErrAuthUnavailable
		}
		defer res.Body.Close()
		if res.StatusCode >= 500 {
			return Principal{}, ErrAuthUnavailable
		}
		var user struct {
			ID string `json:"id"`
		}
		if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&user) != nil || user.ID != claims.Subject {
			return Principal{}, ErrToken
		}
		opts := v.options()
		if jwt.NewValidator(opts...).Validate(claims) != nil {
			return Principal{}, ErrToken
		}
	} else {
		_, err = jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
			kid, ok := t.Header["kid"].(string)
			if !ok || len(kid) > 128 {
				return nil, ErrToken
			}
			return v.key(ctx, kid)
		}, v.options()...)
		if err != nil {
			if errors.Is(err, ErrAuthUnavailable) {
				return Principal{}, ErrAuthUnavailable
			}
			return Principal{}, ErrToken
		}
	}
	if !ValidUUID(claims.Subject) || claims.Role != "authenticated" || claims.ExpiresAt == nil {
		return Principal{}, ErrToken
	}
	return Principal{Subject: claims.Subject, Issuer: claims.Issuer, Expires: claims.ExpiresAt.Time}, nil
}
func (v *Verifier) key(ctx context.Context, kid string) (any, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if key := v.keys[kid]; key != nil && v.clock().Sub(v.fetched) < 10*time.Minute {
		return key, nil
	}
	if !v.fetched.IsZero() && v.clock().Sub(v.fetched) < time.Minute {
		return nil, ErrToken
	}
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(v.URL, "/")+"/auth/v1/.well-known/jwks.json", nil)
	if err != nil {
		return nil, ErrToken
	}
	res, err := v.client().Do(req)
	if err != nil {
		return nil, ErrAuthUnavailable
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 {
		return nil, ErrAuthUnavailable
	}
	var set struct {
		Keys []struct{ KID, KTY, ALG, CRV, N, E, X, Y string } `json:"keys"`
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 131072)).Decode(&set) != nil {
		return nil, ErrToken
	}
	keys := map[string]any{}
	decode := base64.RawURLEncoding.DecodeString
	for _, k := range set.Keys {
		switch k.KTY {
		case "RSA":
			n, e1 := decode(k.N)
			e, e2 := decode(k.E)
			if e1 != nil || e2 != nil || len(e) > 4 || len(n) < 256 {
				continue
			}
			en := new(big.Int).SetBytes(e).Int64()
			if en < 3 || en%2 == 0 {
				continue
			}
			keys[k.KID] = &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: int(en)}
		case "EC":
			x, e1 := decode(k.X)
			y, e2 := decode(k.Y)
			if e1 != nil || e2 != nil || k.CRV != "P-256" {
				continue
			}
			xx, yy := new(big.Int).SetBytes(x), new(big.Int).SetBytes(y)
			if !elliptic.P256().IsOnCurve(xx, yy) {
				continue
			}
			keys[k.KID] = &ecdsa.PublicKey{Curve: elliptic.P256(), X: xx, Y: yy}
		case "OKP":
			x, e := decode(k.X)
			if e == nil && k.CRV == "Ed25519" && len(x) == ed25519.PublicKeySize {
				keys[k.KID] = ed25519.PublicKey(x)
			}
		}
	}
	v.keys = keys
	v.fetched = v.clock()
	if key := keys[kid]; key != nil {
		return key, nil
	}
	return nil, ErrToken
}
