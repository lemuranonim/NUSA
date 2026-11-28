// staging-check is read-only unless an explicit bootstrap/provision flag is set.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/url"
	"nusa/api/internal/platform/runtime"
	"os"
	"strings"
	"time"
)

const projectRef = "hedaedikezigythywwsj"

func connectionFailure(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && (pg.Code == "28P01" || pg.Code == "28000") {
		return errors.New("staging_password_or_login_rejected")
	}
	message := strings.ToLower(err.Error())
	for _, item := range []struct{ phrase, code string }{
		{"unknown authority", "staging_tls_root_untrusted"},
		{"failed to verify certificate", "staging_tls_verification_failed"},
		{"certificate is valid for", "staging_tls_hostname_mismatch"},
		{"tenant or user not found", "staging_tenant_or_username_unknown"},
		{"password authentication failed", "staging_password_or_login_rejected"},
		{"wrong password", "staging_password_or_login_rejected"},
		{"sasl", "staging_authentication_handshake_failed"},
		{"timeout", "staging_connection_timeout"},
		{"no such host", "staging_dns_unavailable"},
		{"connection refused", "staging_network_unavailable"},
		{"network is unreachable", "staging_network_unavailable"},
	} {
		if strings.Contains(message, item.phrase) {
			return errors.New(item.code)
		}
	}
	return errors.New("staging_connect_failed_check_network_tls_and_credentials")
}

func target(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil || (u.Scheme != "postgresql" && u.Scheme != "postgres") || u.Path != "/postgres" {
		return "", errors.New("invalid_staging_connection")
	}
	password, ok := u.User.Password()
	if !ok || password == "" || strings.Contains(password, "YOUR-PASSWORD") {
		return "", errors.New("staging_password_required")
	}
	host := u.Hostname()
	if host != "db."+projectRef+".supabase.co" && !(host == "aws-0-eu-west-1.pooler.supabase.com" && strings.HasSuffix(u.User.Username(), "."+projectRef)) {
		return "", errors.New("wrong_staging_project")
	}
	// Always verify the provider certificate when transmitting the supplied password.
	q := u.Query()
	q.Set("sslmode", "verify-full")
	if ca := os.Getenv("NUSA_STAGING_CA_CERT_PATH"); ca != "" {
		q.Set("sslrootcert", ca)
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}
func run(migrate, provision bool) error {
	dsn, err := target(os.Getenv("NUSA_STAGING_MIGRATION_DATABASE_URL"))
	if err != nil {
		return err
	}
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid_staging_connection")
	}
	config.MaxConns = 1
	config.ConnConfig.ConnectTimeout = 15 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return errors.New("staging_connect_failed")
	}
	defer pool.Close()
	if err = pool.Ping(ctx); err != nil {
		return connectionFailure(err)
	}
	connection, err := pool.Acquire(ctx)
	if err != nil {
		return errors.New("staging_metadata_unavailable")
	}
	clientTLS := false
	if transport, ok := connection.Conn().PgConn().Conn().(*tls.Conn); ok {
		state := transport.ConnectionState()
		clientTLS = state.HandshakeComplete && len(state.VerifiedChains) > 0
	}
	connection.Release()
	if !clientTLS {
		return errors.New("staging_verified_client_tls_required")
	}
	var database, version string
	var upstreamSSL bool
	if err = pool.QueryRow(ctx, "SELECT current_database(),current_setting('server_version'),COALESCE((SELECT ssl FROM pg_stat_ssl WHERE pid=pg_backend_pid()),false)").Scan(&database, &version, &upstreamSSL); err != nil {
		return errors.New("staging_metadata_unavailable")
	}
	rows, err := pool.Query(ctx, "SELECT nspname FROM pg_namespace WHERE nspname IN ('world','core','game','economy','social','governance','life','ops') ORDER BY nspname")
	if err != nil {
		return errors.New("staging_schema_check_failed")
	}
	schemas := []string{}
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			rows.Close()
			return errors.New("staging_schema_check_failed")
		}
		schemas = append(schemas, name)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return errors.New("staging_schema_check_failed")
	}
	if provision {
		work, finish := context.WithTimeout(context.Background(), 90*time.Second)
		defer finish()
		return provisionRuntime(work, pool, dsn)
	}
	if !migrate {
		return json.NewEncoder(os.Stdout).Encode(map[string]any{"project_ref": projectRef, "database": database, "postgres_version": version, "client_tls_verified": clientTLS, "pooler_upstream_ssl_reported_by_postgres": upstreamSSL, "game_schemas_present": schemas, "read_only_check": true, "checked_at": time.Now().UTC()})
	}
	if len(schemas) != 0 {
		return errors.New("staging_bootstrap_requires_empty_game_schemas_review_existing_state")
	}
	// This one-time bootstrap deliberately refuses an already populated game DB.
	// Auth/provider schemas are untouched. No HTTP listener or worker is started.
	pool.Close()
	json.NewEncoder(os.Stdout).Encode(map[string]any{"phase": "staging_bootstrap_started", "project_ref": projectRef, "client_tls_verified": clientTLS})
	work, finish := context.WithTimeout(context.Background(), 5*time.Minute)
	defer finish()
	app, err := runtime.Open(work, runtime.Config{Mode: "production", DatabaseURL: dsn, Origins: "https://nusa-staging.invalid"}, true)
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) {
			return fmt.Errorf("staging_bootstrap_failed_sqlstate_%s", pg.Code)
		}
		return errors.New("staging_bootstrap_failed_details_sanitized")
	}
	defer app.Repo.Close()
	inspector, err := app.Economy.Inspector(work)
	if err != nil {
		return errors.New("staging_inspector_failed")
	}
	var supply, migrationCount, actors int64
	if err = app.Repo.Pool.QueryRow(work, "SELECT (SELECT COALESCE(sum(balance_minor),0) FROM economy.money_accounts WHERE NOT monetary_control),(SELECT count(*) FROM world.schema_migrations),(SELECT count(*) FROM core.actors)").Scan(&supply, &migrationCount, &actors); err != nil {
		return errors.New("staging_bootstrap_verification_failed")
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"phase": "staging_bootstrap_complete", "project_ref": projectRef, "world_id": app.World, "migrations": migrationCount, "actors": actors, "money_supply": supply, "inspector": json.RawMessage(inspector), "checked_at": time.Now().UTC()})
}
func main() {
	apply := flag.Bool("migrate", false, "Bootstrap only this explicitly configured, empty NUSA staging database")
	provision := flag.Bool("provision-runtime", false, "Provision scoped NUSA API/worker logins after separately approved staging access review")
	flag.Parse()
	if *apply && *provision {
		fmt.Fprintln(os.Stderr, "choose_one_staging_operation")
		os.Exit(1)
	}
	if err := run(*apply, *provision); err != nil {
		// Never log driver errors or DSNs: they can contain credential material.
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
