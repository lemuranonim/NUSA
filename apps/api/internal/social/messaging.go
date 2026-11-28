package social

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"time"
)

type space struct{ ID, Kind, Region, Neighborhood, Organization string }

func (s *Service) CanRead(ctx context.Context, tx pgx.Tx, actor, sid string) (space, error) {
	var sp space
	if err := s.player(ctx, tx, actor); err != nil {
		return sp, err
	}
	if err := tx.QueryRow(ctx, "SELECT id::text,kind,COALESCE(region_id::text,''),COALESCE(neighborhood_id::text,''),COALESCE(organization_id::text,'') FROM social.communication_spaces WHERE world_id=$1 AND id=$2", s.World, sid).Scan(&sp.ID, &sp.Kind, &sp.Region, &sp.Neighborhood, &sp.Organization); err != nil {
		return sp, err
	}
	var ok bool
	switch sp.Kind {
	case "region":
		return sp, nil
	case "neighborhood":
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.residencies r JOIN social.neighborhoods n ON n.id=r.neighborhood_id WHERE r.actor_id=$1 AND r.ended_at IS NULL AND (r.neighborhood_id=$2 OR n.parent_id=$2))", actor, sp.Neighborhood).Scan(&ok); err != nil {
			return sp, err
		}
	case "organization":
		return sp, s.member(ctx, tx, actor, sp.Organization)
	case "dm":
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social.space_memberships WHERE space_id=$1 AND actor_id=$2 AND status='active') AND NOT EXISTS(SELECT 1 FROM social.space_memberships m JOIN social.relationships b ON b.world_id=$3 AND b.kind='block' AND b.status='active' AND ((b.source_id=$2 AND b.target_id=m.actor_id) OR (b.target_id=$2 AND b.source_id=m.actor_id)) WHERE m.space_id=$1 AND m.actor_id<>$2)`, sid, actor, s.World).Scan(&ok); err != nil {
			return sp, err
		}
	}
	if !ok {
		return sp, ErrForbidden
	}
	return sp, nil
}
func (s *Service) OpenDM(ctx context.Context, actor, key, target string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "conversation.open", target, func(tx pgx.Tx) (any, error) {
		if actor == target {
			return nil, ErrInvalid
		}
		if err := s.player(ctx, tx, target); err != nil {
			return nil, err
		}
		bad, err := s.blocked(ctx, tx, actor, target)
		if err != nil {
			return nil, err
		}
		if bad {
			return nil, ErrForbidden
		}
		var allowed bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM social.profiles p WHERE p.actor_id=$3 AND p.allow_dm) AND EXISTS(SELECT 1 FROM social.relationships WHERE world_id=$1 AND kind IN ('friend','professional') AND status='active' AND ((source_id=$2 AND target_id=$3) OR (source_id=$3 AND target_id=$2)))`, s.World, actor, target).Scan(&allowed); err != nil {
			return nil, err
		}
		if !allowed {
			return nil, ErrForbidden
		}
		sid := id(s.World + ":dm:" + pair(actor, target))
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.communication_spaces WHERE id=$1)", sid).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			if err = s.space(ctx, tx, sid, "dm", "", "", "", pair(actor, target), now); err != nil {
				return nil, err
			}
			for _, a := range []string{actor, target} {
				if _, err = tx.Exec(ctx, "INSERT INTO social.space_memberships VALUES($1,$2,'active')", sid, a); err != nil {
					return nil, err
				}
			}
		}
		return map[string]string{"space_id": sid}, nil
	})
}
func (s *Service) Send(ctx context.Context, actor, key, sid, body, locale string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "message.send", struct{ Space, Body, Locale string }{sid, body, locale}, func(tx pgx.Tx) (any, error) {
		if !safeText(body, 2000) || (locale != "id-ID" && locale != "en-US") {
			return nil, ErrInvalid
		}
		sp, err := s.CanRead(ctx, tx, actor, sid)
		if err != nil {
			return nil, err
		}
		if sp.Kind == "region" {
			var home bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.residencies WHERE actor_id=$1 AND region_id=$2 AND ended_at IS NULL)", actor, sp.Region).Scan(&home); err != nil {
				return nil, err
			}
			if !home {
				return nil, ErrForbidden
			}
		}
		var muted bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.mutes WHERE actor_id=$1 AND space_id=$2 AND ends_at>$3)", actor, sid, now.UTC()).Scan(&muted); err != nil {
			return nil, err
		}
		if muted {
			return nil, ErrForbidden
		}
		if sp.Kind == "dm" {
			var allowed bool
			if err = tx.QueryRow(ctx, "SELECT bool_and(p.allow_dm) FROM social.space_memberships m JOIN social.profiles p ON p.actor_id=m.actor_id WHERE m.space_id=$1 AND m.actor_id<>$2", sid, actor).Scan(&allowed); err != nil {
				return nil, err
			}
			if !allowed {
				return nil, ErrForbidden
			}
		}
		if err = s.rate(ctx, tx, actor, "message", 6, now); err != nil {
			return nil, err
		}
		mid := id(actor + ":message:" + key)
		var sequence int64
		if err = tx.QueryRow(ctx, "INSERT INTO social.messages(id,space_id,author_id,body,locale,created_at) VALUES($1,$2,$3,$4,$5,$6) RETURNING sequence", mid, sid, actor, body, locale, now.UTC()).Scan(&sequence); err != nil {
			return nil, err
		}
		return map[string]any{"id": mid, "sequence": sequence, "body": body, "locale": locale}, nil
	})
}
func (s *Service) Messages(ctx context.Context, actor, sid string, after int64) (json.RawMessage, error) {
	tx, err := s.Economy.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = s.CanRead(ctx, tx, actor, sid); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	err = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(v) ORDER BY v.sequence),'[]') FROM (SELECT m.id,m.sequence,m.author_id,a.name author_name,m.body,m.locale,m.created_at FROM social.messages m JOIN economy.actors a ON a.id=m.author_id WHERE m.space_id=$1 AND m.status='visible' AND m.sequence>$2 AND NOT EXISTS(SELECT 1 FROM social.relationships b WHERE b.world_id=$3 AND b.kind='block' AND b.status='active' AND ((b.source_id=$4 AND b.target_id=m.author_id) OR (b.target_id=$4 AND b.source_id=m.author_id))) ORDER BY m.sequence DESC LIMIT 50) v`, sid, after, s.World, actor).Scan(&raw)
	if err != nil {
		return nil, err
	}
	return raw, tx.Commit(ctx)
}
func (s *Service) Translate(ctx context.Context, actor, key, message, locale, body string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "message.translation", struct{ Message, Locale, Body string }{message, locale, body}, func(tx pgx.Tx) (any, error) {
		if locale != "id-ID" && locale != "en-US" {
			return nil, ErrInvalid
		}
		var sid, author, original string
		if err := tx.QueryRow(ctx, "SELECT m.space_id::text,m.author_id::text,m.body FROM social.messages m JOIN social.communication_spaces s ON s.id=m.space_id WHERE s.world_id=$1 AND m.id=$2 AND m.status='visible'", s.World, message).Scan(&sid, &author, &original); err != nil {
			return nil, err
		}
		if _, err := s.CanRead(ctx, tx, actor, sid); err != nil {
			return nil, err
		}
		blocked, err := s.blocked(ctx, tx, actor, author)
		if err != nil {
			return nil, err
		}
		if blocked {
			return nil, ErrForbidden
		}
		if body != "" {
			if author != actor || !safeText(body, 4000) {
				return nil, ErrForbidden
			}
			if _, err = tx.Exec(ctx, "INSERT INTO social.message_translations VALUES($1,$2,$3,$4,$5) ON CONFLICT(message_id,locale) DO UPDATE SET body=EXCLUDED.body,created_at=EXCLUDED.created_at", message, locale, body, actor, now.UTC()); err != nil {
				return nil, err
			}
		}
		var translation string
		err = tx.QueryRow(ctx, "SELECT body FROM social.message_translations WHERE message_id=$1 AND locale=$2", message, locale).Scan(&translation)
		if err != nil && err != pgx.ErrNoRows {
			return nil, err
		}
		status := "not_available"
		if translation != "" {
			status = "author_translation"
		}
		return map[string]string{"original": original, "translation": translation, "locale": locale, "status": status}, nil
	})
}
func (s *Service) Report(ctx context.Context, actor, key, message, reason string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "report.create", struct{ Message, Reason string }{message, reason}, func(tx pgx.Tx) (any, error) {
		if !safeText(reason, 500) || len([]rune(reason)) < 3 {
			return nil, ErrInvalid
		}
		var sid string
		if err := tx.QueryRow(ctx, "SELECT m.space_id::text FROM social.messages m JOIN social.communication_spaces s ON s.id=m.space_id WHERE s.world_id=$1 AND m.id=$2", s.World, message).Scan(&sid); err != nil {
			return nil, err
		}
		if _, err := s.CanRead(ctx, tx, actor, sid); err != nil {
			return nil, err
		}
		if err := s.rate(ctx, tx, actor, "report", 5, now); err != nil {
			return nil, err
		}
		rid := id(actor + ":report:" + message)
		_, err := tx.Exec(ctx, "INSERT INTO social.content_reports VALUES($1,$2,$3,$4,$5,'open',$6) ON CONFLICT(reporter_id,message_id) DO NOTHING", rid, s.World, actor, message, reason, now.UTC())
		return map[string]string{"id": rid, "status": "open"}, err
	})
}
func (s *Service) canModerate(ctx context.Context, tx pgx.Tx, actor string, sp space, now time.Time) error {
	var global, private bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.moderators WHERE world_id=$1 AND actor_id=$2),EXISTS(SELECT 1 FROM social.moderators WHERE world_id=$1 AND actor_id=$2 AND review_private)", s.World, actor).Scan(&global, &private); err != nil {
		return err
	}
	if sp.Kind == "dm" {
		if private {
			return nil
		}
		return ErrForbidden
	}
	if global {
		return nil
	}
	if sp.Kind == "organization" {
		return s.role(ctx, tx, actor, sp.Organization, now, "chairperson", "moderator")
	}
	return ErrForbidden
}
func (s *Service) Review(ctx context.Context, actor, key, rid, action, reason string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "report.review", struct{ Report, Action, Reason string }{rid, action, reason}, func(tx pgx.Tx) (any, error) {
		if !safeText(reason, 500) || (action != "hide" && action != "mute" && action != "reject") {
			return nil, ErrInvalid
		}
		var sid, mid, author, body, status, kind, org string
		if err := tx.QueryRow(ctx, "SELECT m.space_id::text,m.id::text,m.author_id::text,m.body,r.status,sp.kind,COALESCE(sp.organization_id::text,'') FROM social.content_reports r JOIN social.messages m ON m.id=r.message_id JOIN social.communication_spaces sp ON sp.id=m.space_id WHERE r.world_id=$1 AND r.id=$2", s.World, rid).Scan(&sid, &mid, &author, &body, &status, &kind, &org); err != nil {
			return nil, err
		}
		if err := s.canModerate(ctx, tx, actor, space{ID: sid, Kind: kind, Organization: org}, now); err != nil {
			return nil, err
		}
		if status != "open" {
			return nil, ErrState
		}
		if action == "hide" {
			if _, err := tx.Exec(ctx, "UPDATE social.messages SET status='hidden' WHERE id=$1", mid); err != nil {
				return nil, err
			}
		}
		if action == "mute" {
			if _, err := tx.Exec(ctx, "INSERT INTO social.mutes VALUES($1,$2,$3,$4) ON CONFLICT(actor_id,space_id) DO UPDATE SET ends_at=EXCLUDED.ends_at,reason=EXCLUDED.reason", author, sid, now.Add(time.Hour).UTC(), reason); err != nil {
				return nil, err
			}
		}
		next := "resolved"
		if action == "reject" {
			next = "rejected"
		}
		if _, err := tx.Exec(ctx, "UPDATE social.content_reports SET status=$2 WHERE id=$1", rid, next); err != nil {
			return nil, err
		}
		if _, err := tx.Exec(ctx, "INSERT INTO social.moderation_actions VALUES($1,$2,$3,$4,$5,$6)", id(actor+":review:"+key), rid, actor, action, reason, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]string{"status": next, "reviewed_message_id": mid, "reviewed_evidence": body}, s.audit(ctx, tx, "review:"+rid, "social.moderation.reviewed", actor, rid, "private", map[string]string{"action": action}, now)
	})
}
