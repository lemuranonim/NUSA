package social

import (
	"context"
	"github.com/jackc/pgx/v5"
	"time"
)

func (s *Service) blocked(ctx context.Context, tx pgx.Tx, a, b string) (bool, error) {
	var blocked bool
	err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM social.relationships WHERE world_id=$1 AND kind='block' AND status='active' AND ((source_id=$2 AND target_id=$3) OR (source_id=$3 AND target_id=$2)))", s.World, a, b).Scan(&blocked)
	return blocked, err
}
func (s *Service) Follow(ctx context.Context, actor, key, target string, active bool, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "follow", struct {
		Target string
		Active bool
	}{target, active}, func(tx pgx.Tx) (any, error) {
		if actor == target {
			return nil, ErrInvalid
		}
		if err := s.player(ctx, tx, target); err != nil {
			return nil, err
		}
		b, err := s.blocked(ctx, tx, actor, target)
		if err != nil {
			return nil, err
		}
		if b {
			return nil, ErrForbidden
		}
		status := "inactive"
		if active {
			status = "active"
		}
		_, err = tx.Exec(ctx, "INSERT INTO social.relationships VALUES($1,$2,$3,'follow',$4,$5) ON CONFLICT(world_id,source_id,target_id,kind) DO UPDATE SET status=EXCLUDED.status", s.World, actor, target, status, now.UTC())
		return map[string]bool{"following": active}, err
	})
}
func (s *Service) FriendRequest(ctx context.Context, actor, key, target string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "friend.request", target, func(tx pgx.Tx) (any, error) {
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
		if err = s.rate(ctx, tx, actor, "friend-request", 10, now); err != nil {
			return nil, err
		}
		var existing, status, source, destination string
		err = tx.QueryRow(ctx, `SELECT id::text,status,source_id::text,target_id::text FROM social.friend_requests WHERE world_id=$1 AND pair_key=$2 AND (status='pending' OR (status='accepted' AND EXISTS(SELECT 1 FROM social.relationships WHERE world_id=$1 AND kind='friend' AND status='active' AND source_id=LEAST($3::uuid,$4::uuid) AND target_id=GREATEST($3::uuid,$4::uuid)))) ORDER BY created_at DESC LIMIT 1`, s.World, pair(actor, target), actor, target).Scan(&existing, &status, &source, &destination)
		if err == nil {
			return map[string]string{"id": existing, "status": status, "source_id": source, "target_id": destination}, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
		request := id(actor + ":friend:" + key)
		if _, err = tx.Exec(ctx, "INSERT INTO social.friend_requests VALUES($1,$2,$3,$4,$5,'pending',$6)", request, s.World, actor, target, pair(actor, target), now.UTC()); err != nil {
			return nil, err
		}
		if err = s.notify(ctx, tx, request, target, "social.friend.requested", map[string]string{"actor_id": actor}, now); err != nil {
			return nil, err
		}
		return map[string]string{"id": request, "status": "pending", "source_id": actor, "target_id": target}, nil
	})
}
func (s *Service) AcceptFriend(ctx context.Context, actor, key, request string, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "friend.accept", request, func(tx pgx.Tx) (any, error) {
		var source, target, status string
		if err := tx.QueryRow(ctx, "SELECT source_id::text,target_id::text,status FROM social.friend_requests WHERE world_id=$1 AND id=$2", s.World, request).Scan(&source, &target, &status); err != nil {
			return nil, err
		}
		if target != actor {
			return nil, ErrForbidden
		}
		bad, err := s.blocked(ctx, tx, source, target)
		if err != nil {
			return nil, err
		}
		if bad {
			return nil, ErrForbidden
		}
		if status == "accepted" {
			return map[string]bool{"accepted": true}, nil
		}
		if status != "pending" {
			return nil, ErrState
		}
		if _, err = tx.Exec(ctx, "UPDATE social.friend_requests SET status='accepted' WHERE id=$1", request); err != nil {
			return nil, err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO social.relationships VALUES($1,LEAST($2::uuid,$3::uuid),GREATEST($2::uuid,$3::uuid),'friend','active',$4) ON CONFLICT(world_id,source_id,target_id,kind) DO UPDATE SET status='active'", s.World, source, target, now.UTC()); err != nil {
			return nil, err
		}
		return map[string]bool{"accepted": true}, s.notify(ctx, tx, request+":accepted", source, "social.friend.accepted", map[string]string{"actor_id": actor}, now)
	})
}
func (s *Service) Block(ctx context.Context, actor, key, target string, active bool, now time.Time) ([]byte, error) {
	return s.command(ctx, actor, key, "block", struct {
		Target string
		Active bool
	}{target, active}, func(tx pgx.Tx) (any, error) {
		if target == actor {
			return nil, ErrInvalid
		}
		if err := s.player(ctx, tx, target); err != nil {
			return nil, err
		}
		status := "inactive"
		if active {
			status = "active"
		}
		if _, err := tx.Exec(ctx, "INSERT INTO social.relationships VALUES($1,$2,$3,'block',$4,$5) ON CONFLICT(world_id,source_id,target_id,kind) DO UPDATE SET status=EXCLUDED.status", s.World, actor, target, status, now.UTC()); err != nil {
			return nil, err
		}
		if active {
			if _, err := tx.Exec(ctx, "UPDATE social.relationships SET status='inactive' WHERE world_id=$1 AND kind<>'block' AND ((source_id=$2 AND target_id=$3) OR (source_id=$3 AND target_id=$2))", s.World, actor, target); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, "UPDATE social.friend_requests SET status='cancelled' WHERE world_id=$1 AND pair_key=$2 AND status='pending'", s.World, pair(actor, target)); err != nil {
				return nil, err
			}
		}
		return map[string]bool{"blocked": active}, s.audit(ctx, tx, actor+":block:"+key, "social.relationship.blocked", actor, "", "private", map[string]string{"target_id": target}, now)
	})
}
