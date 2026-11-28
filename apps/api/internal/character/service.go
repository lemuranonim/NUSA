package character

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/unicode/norm"
	"nusa/api/internal/economy"
	"nusa/api/internal/life"
	"nusa/api/internal/platform/security"
	"nusa/api/internal/world/domain"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrName = errors.New("character_name_unavailable")
var ErrMissing = errors.New("character_not_created")

type Request struct {
	World  string `json:"world_code"`
	Name   string `json:"display_name"`
	Region string `json:"residence_region_code"`
}
type Service struct {
	Economy   *economy.Store
	WorldCode string
}

func Name(raw string) (string, error) {
	v := norm.NFKC.String(strings.TrimSpace(raw))
	if utf8.RuneCountInString(v) < 3 || utf8.RuneCountInString(v) > 24 {
		return "", economy.ErrInvalid
	}
	for _, r := range v {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '\'' {
			return "", economy.ErrInvalid
		}
	}
	return v, nil
}
func (s *Service) Create(ctx context.Context, p security.Principal, key string, r Request, now time.Time) ([]byte, error) {
	if !security.ValidUUID(p.Subject) || p.Issuer == "" {
		return nil, economy.ErrAuthentication
	}
	name, err := Name(r.Name)
	if err != nil {
		return nil, err
	}
	r.Name = name
	if r.World != s.WorldCode {
		return nil, economy.ErrForbidden
	}
	raw, err := s.Economy.IdentityCommand(ctx, p.Subject, key, "character.create", r, func(tx pgx.Tx) (any, error) {
		var existing, existingName, region string
		err := tx.QueryRow(ctx, "SELECT c.actor_id::text,c.display_name,r.code FROM game.characters c JOIN social.residencies d ON d.actor_id=c.actor_id AND d.ended_at IS NULL JOIN world.regions r ON r.id=d.region_id WHERE c.world_id=$1 AND c.auth_user_id=$2", s.Economy.World, p.Subject).Scan(&existing, &existingName, &region)
		if err == nil {
			if existingName != r.Name || region != r.Region {
				return nil, economy.ErrConflict
			}
			return map[string]string{"character_id": existing, "actor_id": existing}, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		var taken bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM game.characters WHERE world_id=$1 AND name_key=lower(btrim($2)))", s.Economy.World, r.Name).Scan(&taken); err != nil {
			return nil, err
		}
		if taken {
			return nil, ErrName
		}
		if err = tx.QueryRow(ctx, "SELECT id::text FROM world.regions WHERE world_id=$1 AND code=$2 AND region_type IN ('village','urban_village')", s.Economy.World, r.Region).Scan(&region); err != nil {
			return nil, economy.ErrInvalid
		}
		if _, err = tx.Exec(ctx, "INSERT INTO core.auth_identities(id,issuer) VALUES($1,$2) ON CONFLICT DO NOTHING", p.Subject, p.Issuer); err != nil {
			return nil, err
		}
		var issuer string
		if err = tx.QueryRow(ctx, "SELECT issuer FROM core.auth_identities WHERE id=$1", p.Subject).Scan(&issuer); err != nil {
			return nil, err
		}
		if issuer != p.Issuer {
			return nil, economy.ErrForbidden
		}
		actor := domain.StableID("character:" + s.Economy.World + ":" + p.Subject)
		if err = s.Economy.ProvisionCharacter(ctx, tx, actor, r.Name, region); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "UPDATE game.characters SET auth_user_id=$2,identity_source='supabase' WHERE actor_id=$1", actor, p.Subject); err != nil {
			return nil, err
		}
		// The same in-transaction hook installs citizenship, residence, profile and
		// energy. A failure in any domain rolls the actor and starter transfer back.
		if s.Economy.CharacterCreated != nil {
			if err = s.Economy.CharacterCreated(ctx, tx, actor, now); err != nil {
				return nil, err
			}
		}
		return map[string]string{"character_id": actor, "actor_id": actor}, nil
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return nil, ErrName
	}
	return raw, err
}
func (s *Service) View(ctx context.Context, p security.Principal) (map[string]any, error) {
	var raw []byte
	err := s.Economy.Pool.QueryRow(ctx, `SELECT jsonb_build_object('character_id',c.id,'actor_id',c.actor_id,'display_name',c.display_name,'identity_source',c.identity_source,'status',c.status,'world_id',c.world_id,'level',COALESCE(1+p.xp/100,1),'experience',COALESCE(p.xp,0),'energy',COALESCE(`+life.ProjectedEnergySQL(3)+`,100),'energy_as_of',$3::timestamptz,'residence',jsonb_build_object('region_id',r.id,'code',r.code,'name',r.name)) FROM game.characters c LEFT JOIN life.profiles p ON p.actor_id=c.actor_id LEFT JOIN social.residencies d ON d.actor_id=c.actor_id AND d.ended_at IS NULL LEFT JOIN world.regions r ON r.id=d.region_id WHERE c.world_id=$1 AND c.auth_user_id=$2 AND c.status='active'`, s.Economy.World, p.Subject, time.Now().UTC()).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrMissing
	}
	if err != nil {
		return nil, err
	}
	var v map[string]any
	err = json.Unmarshal(raw, &v)
	return v, err
}
