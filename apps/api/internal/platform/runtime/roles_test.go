package runtime

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPostgresRuntimeRolesAllowGameAccessWithoutOwnerOrAuthAccess(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	tx, err := f.a.Repo.Pool.Begin(ctx)
	must(t, err)
	defer tx.Rollback(ctx)
	// Everything, including the globally named fixture roles, rolls back.
	apiRole := fmt.Sprintf("nusa_test_api_%d", time.Now().UnixNano())
	workerRole := fmt.Sprintf("nusa_test_worker_%d", time.Now().UnixNano())
	source, err := os.ReadFile("../../../../../deployments/postgres/runtime-roles.sql")
	must(t, err)
	sql := strings.ReplaceAll(strings.ReplaceAll(string(source), "nusa_api_runtime", apiRole), "nusa_worker_runtime", workerRole)
	_, err = tx.Exec(ctx, "CREATE SCHEMA auth; CREATE TABLE auth.users(id text); INSERT INTO auth.users VALUES('fixture-private')")
	must(t, err)
	_, err = tx.Exec(ctx, sql)
	must(t, err)
	for _, role := range []string{apiRole, workerRole} {
		_, err = tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize())
		must(t, err)
		var elevated, authAccess, gameRead, gameWrite bool
		err = tx.QueryRow(ctx, `SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR has_schema_privilege(current_user,'world','CREATE'), has_table_privilege(current_user,(SELECT c.oid FROM pg_class c JOIN pg_namespace n ON c.relnamespace=n.oid WHERE n.nspname='auth' AND c.relname='users'),'SELECT'), has_table_privilege(current_user,'game.characters','SELECT'), has_table_privilege(current_user,'economy.money_accounts','UPDATE') FROM pg_roles WHERE rolname=current_user`).Scan(&elevated, &authAccess, &gameRead, &gameWrite)
		must(t, err)
		if elevated || authAccess || !gameRead || !gameWrite {
			t.Fatal("runtime privilege boundary failed")
		}
		var actors int
		must(t, tx.QueryRow(ctx, "SELECT count(*) FROM core.actors").Scan(&actors))
		if actors == 0 {
			t.Fatal("RLS hid seeded world from runtime")
		}
		_, err = tx.Exec(ctx, "UPDATE economy.money_accounts SET balance_minor=balance_minor WHERE false")
		must(t, err)
		_, err = tx.Exec(ctx, "RESET ROLE")
		must(t, err)
	}
}
