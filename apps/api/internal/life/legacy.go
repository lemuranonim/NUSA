package life

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"nusa/api/internal/economy"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type LegacyPlayer struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	XP     int            `json:"xp"`
	Skills map[string]int `json:"skills"`
}
type LegacyArchive struct {
	players map[string]*LegacyPlayer
	secret  []byte
	hash    string
}

func LoadLegacy(directory string) *LegacyArchive {
	raw, err := os.ReadFile(filepath.Join(directory, "world.json"))
	if err != nil || len(raw) > 8<<20 {
		return nil
	}
	secret, err := os.ReadFile(filepath.Join(directory, "session.key"))
	if err != nil || len(secret) < 32 {
		return nil
	}
	var world struct {
		Players map[string]*LegacyPlayer `json:"players"`
	}
	if json.Unmarshal(raw, &world) != nil {
		return nil
	}
	sum := sha256.Sum256(raw)
	return &LegacyArchive{world.Players, secret, hex.EncodeToString(sum[:])}
}
func (l *LegacyArchive) Player(token string, now time.Time) *LegacyPlayer {
	if l == nil {
		return nil
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || len(parts[0]) != 32 {
		return nil
	}
	expiry, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || expiry <= now.Unix() {
		return nil
	}
	mac := hmac.New(sha256.New, l.secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
		return nil
	}
	return l.players[parts[0]]
}
func (s *Service) Import(ctx context.Context, a, key, token string, now time.Time) ([]byte, error) {
	p := s.Legacy.Player(token, now)
	if p == nil {
		return nil, economy.ErrForbidden
	}
	return s.Economy.Command(ctx, a, key, "life.legacy", p.ID, func(tx pgx.Tx) (any, error) {
		if err := s.ensure(ctx, tx, a, now); err != nil {
			return nil, err
		}
		var linked bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM life.legacy_links WHERE actor_id=$1 OR (world_id=$2 AND legacy_id=$3))", a, s.World, p.ID).Scan(&linked); err != nil {
			return nil, err
		}
		if linked {
			return nil, economy.ErrConflict
		}
		if _, err := tx.Exec(ctx, "INSERT INTO life.legacy_links VALUES($1,$2,$3,$4,$5,$6)", s.World, p.ID, a, p.Name, s.Legacy.hash, now.UTC()); err != nil {
			return nil, err
		}
		_, err := tx.Exec(ctx, `UPDATE life.profiles SET xp=GREATEST(xp,$2),agriculture=GREATEST(agriculture,$3),trade=GREATEST(trade,$4),civic=GREATEST(civic,$5) WHERE actor_id=$1`, a, max(0, min(1000000, p.XP)), max(1, min(100, p.Skills["agriculture"])), max(1, min(100, p.Skills["trade"])), max(1, min(100, p.Skills["civic"])))
		return map[string]bool{"linked": true}, err
	})
}
