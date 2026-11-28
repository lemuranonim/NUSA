package ops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/http"
	"strings"
	"time"
)

type Dispatcher struct {
	Pool               *pgxpool.Pool
	World, URL, Secret string
	Client             *http.Client
}

func (d *Dispatcher) Run(ctx context.Context, now time.Time) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT e.event_id::text,e.event_type,e.visibility,COALESCE(c.auth_user_id::text,'') FROM core.outbox_events e LEFT JOIN game.characters c ON c.actor_id=e.actor_id WHERE e.world_id=$1 AND e.published_at IS NULL AND e.next_attempt_at<=$2 ORDER BY e.occurred_at,e.event_id LIMIT 100 FOR UPDATE OF e SKIP LOCKED`, d.World, now)
	if err != nil {
		return err
	}
	type event struct{ ID, Type, Visibility, Subject string }
	events := []event{}
	for rows.Next() {
		var e event
		if err = rows.Scan(&e.ID, &e.Type, &e.Visibility, &e.Subject); err != nil {
			rows.Close()
			return err
		}
		events = append(events, e)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, e := range events {
		topic := ""
		if e.Visibility == "public" {
			topic = "world:" + d.World
		} else if e.Subject != "" {
			topic = "user:" + e.Subject
		}
		// Broadcast invalidations only. No balances, DM text, ballot choices,
		// membership lists, or JWTs ever enter realtime payloads.
		if d.URL != "" && d.Secret != "" && topic != "" {
			body, _ := json.Marshal(map[string]any{"messages": []any{map[string]any{"topic": topic, "event": "invalidate", "private": true, "payload": map[string]any{"event_id": e.ID, "event_type": e.Type, "world_id": d.World, "event_version": 1}}}})
			req, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(d.URL, "/")+"/realtime/v1/api/broadcast", bytes.NewReader(body))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("apikey", d.Secret)
			if strings.Count(d.Secret, ".") == 2 {
				req.Header.Set("Authorization", "Bearer "+d.Secret)
			}
			client := d.Client
			if client == nil {
				client = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			}
			res, sendErr := client.Do(req)
			if res != nil {
				io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
				res.Body.Close()
			}
			if sendErr != nil || res == nil || res.StatusCode < 200 || res.StatusCode >= 300 {
				if _, err = tx.Exec(ctx, "UPDATE core.outbox_events SET attempt_count=attempt_count+1,next_attempt_at=$2,last_error_code='broadcast_failed' WHERE event_id=$1", e.ID, now.Add(time.Minute)); err != nil {
					return err
				}
				continue
			}
		}
		if _, err = tx.Exec(ctx, "INSERT INTO core.processed_events(event_id,consumer) VALUES($1,'notification-invalidation') ON CONFLICT DO NOTHING", e.ID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE core.outbox_events SET published_at=$2,attempt_count=attempt_count+1,last_error_code=NULL WHERE event_id=$1", e.ID, now); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return nil
}

var ErrUnavailable = errors.New("runtime_unavailable")
