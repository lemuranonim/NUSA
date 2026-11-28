package economy

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
)

// Local delivery target for the outbox. Replaying after a publisher crash is
// harmless because feed IDs are unique and acknowledgment shares the transaction.
// A future remote publisher must provide the same deduplication contract.
func (s *Store) PublishEvents(ctx context.Context) error {
	return s.transaction(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO economy.event_feed(event_id,world_id,event_type,payload)
 SELECT id::text,world_id,event_type,payload FROM economy.outbox_events WHERE world_id=$1 AND published_at IS NULL ORDER BY created_at,id LIMIT 100 ON CONFLICT(event_id) DO NOTHING`, s.World)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE economy.outbox_events o SET published_at=clock_timestamp() WHERE o.world_id=$1 AND o.published_at IS NULL AND EXISTS(SELECT 1 FROM economy.event_feed f WHERE f.event_id=o.id::text)`, s.World); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO economy.event_feed(event_id,world_id,event_type,payload) SELECT 'world:'||event_id,world_id,event_type,payload FROM world.outbox_events WHERE world_id=$1 AND published_at IS NULL ORDER BY tick_no LIMIT 100 ON CONFLICT(event_id) DO NOTHING`, s.World); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE world.outbox_events o SET published_at=clock_timestamp() WHERE o.world_id=$1 AND o.published_at IS NULL AND EXISTS(SELECT 1 FROM economy.event_feed f WHERE f.event_id='world:'||o.event_id)`, s.World)
		return err
	})
}
func (h *HTTP) metrics(w http.ResponseWriter, r *http.Request) {
	tx, err := h.Store.Pool.Begin(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	var trades, jobs, shipments, failedJournals, pending int64
	err = tx.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM economy.market_trades WHERE world_id=$1),
 (SELECT count(*) FROM economy.production_jobs WHERE world_id=$1 AND status='completed'),
 (SELECT count(*) FROM economy.shipments WHERE world_id=$1 AND status='delivered'),
 (SELECT count(*) FROM (SELECT journal_id FROM economy.ledger_entries WHERE world_id=$1 GROUP BY journal_id HAVING sum(amount_minor)<>0) t),
 (SELECT count(*) FROM economy.outbox_events WHERE world_id=$1 AND published_at IS NULL)`, h.Store.World).Scan(&trades, &jobs, &shipments, &failedJournals, &pending)
	if err != nil {
		httpError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	_, _ = fmt.Fprintf(w, "nusa_economy_trades_total %d\nnusa_economy_production_completed_total %d\nnusa_economy_shipments_delivered_total %d\nnusa_economy_unbalanced_journals %d\nnusa_economy_outbox_pending %d\n", trades, jobs, shipments, failedJournals, pending)
}
