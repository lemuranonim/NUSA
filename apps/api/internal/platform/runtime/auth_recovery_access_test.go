package runtime

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestRecoveryLookupHasOnlyScopedExecuteAccess(t *testing.T) {
	f := setup(t) // Fresh, disposable localhost nusa_test_arch_* database.
	ctx := context.Background()
	roles := []string{
		fmt.Sprintf("nusa_test_recovery_api_%d", time.Now().UnixNano()),
		fmt.Sprintf("nusa_test_recovery_anon_%d", time.Now().UnixNano()),
		fmt.Sprintf("nusa_test_recovery_auth_%d", time.Now().UnixNano()),
		fmt.Sprintf("nusa_test_recovery_worker_%d", time.Now().UnixNano()),
	}
	for _, role := range roles {
		_, err := f.a.Repo.Pool.Exec(ctx, "CREATE ROLE "+pgx.Identifier{role}.Sanitize()+" NOLOGIN")
		must(t, err)
	}
	t.Cleanup(func() {
		for _, role := range roles {
			if !strings.HasPrefix(role, "nusa_test_recovery_") {
				panic("unsafe test role cleanup")
			}
			quoted := pgx.Identifier{role}.Sanitize()
			_, err := f.a.Repo.Pool.Exec(ctx, "DROP OWNED BY "+quoted)
			if err != nil {
				t.Error(err)
				continue
			}
			_, err = f.a.Repo.Pool.Exec(ctx, "DROP ROLE "+quoted)
			if err != nil {
				t.Error(err)
			}
		}
	})
	_, err := f.a.Repo.Pool.Exec(ctx, `
CREATE SCHEMA auth;
CREATE TABLE auth.users(email text, deleted_at timestamptz, is_anonymous boolean);
INSERT INTO auth.users VALUES ('registered@example.test',NULL,false),('deleted@example.test',now(),false),('anon@example.test',NULL,true);
`)
	must(t, err)
	source, err := os.ReadFile("../../../../../deployments/supabase/auth-recovery-check.sql")
	must(t, err)
	query := strings.ReplaceAll(string(source), "nusa_api_staging", pgx.Identifier{roles[0]}.Sanitize())
	query = strings.ReplaceAll(query, "FROM anon, authenticated, nusa_worker_staging", "FROM "+pgx.Identifier{roles[1]}.Sanitize()+", "+pgx.Identifier{roles[2]}.Sanitize()+", "+pgx.Identifier{roles[3]}.Sanitize())
	_, err = f.a.Repo.Pool.Exec(ctx, query)
	must(t, err)
	for _, role := range roles {
		_, err = f.a.Repo.Pool.Exec(ctx, "GRANT USAGE ON SCHEMA core TO "+pgx.Identifier{role}.Sanitize())
		must(t, err)
	}
	for _, tc := range []struct {
		email  string
		exists bool
	}{
		{" REGISTERED@EXAMPLE.TEST ", true}, {"unknown@example.test", false},
		{"deleted@example.test", false}, {"anon@example.test", false}, {"' OR true --", false},
	} {
		tx, err := f.a.Repo.Pool.Begin(ctx)
		must(t, err)
		_, err = tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{roles[0]}.Sanitize())
		must(t, err)
		var exists bool
		err = tx.QueryRow(ctx, "SELECT core.auth_email_registered($1)", tc.email).Scan(&exists)
		must(t, err)
		must(t, tx.Rollback(ctx))
		if exists != tc.exists {
			t.Fatalf("incorrect scoped lookup for fixture %q", tc.email)
		}
	}
	for i, role := range roles {
		for _, query := range []string{"SELECT * FROM auth.users", "SELECT core.auth_email_registered('registered@example.test')"} {
			if i == 0 && strings.Contains(query, "auth_email_registered") {
				continue
			}
			tx, err := f.a.Repo.Pool.Begin(ctx)
			must(t, err)
			_, err = tx.Exec(ctx, "SET LOCAL ROLE "+pgx.Identifier{role}.Sanitize())
			must(t, err)
			_, denied := tx.Exec(ctx, query)
			must(t, tx.Rollback(ctx))
			if denied == nil {
				t.Fatal("role gained direct Auth access or unapproved execute permission")
			}
		}
	}
	handler := f.a.Handler()
	call := func(email, origin string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/auth/recovery-check", strings.NewReader(fmt.Sprintf(`{"email":%q}`, email)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := call("registered@example.test", "https://untrusted.example"); w.Code != 403 {
		t.Fatal("untrusted origin allowed")
	}
	if w := call("unknown@example.test", "http://127.0.0.1:3000"); w.Code != 404 || !strings.Contains(w.Body.String(), "ACCOUNT_NOT_REGISTERED") {
		t.Fatal("unknown account response missing from API envelope")
	}
	if w := call("registered@example.test", "http://127.0.0.1:3000"); w.Code != 200 || !strings.Contains(w.Body.String(), `"registered":true`) {
		t.Fatal("registered account check failed without a player session")
	}
	limited := false
	for i := 0; i < 10; i++ {
		if w := call("registered@example.test", "http://127.0.0.1:3000"); w.Code == 429 {
			limited = true
			break
		}
	}
	if !limited {
		t.Fatal("persistent per-email limit was not enforced")
	}
}
