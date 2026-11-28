package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"nusa/api/internal/platform/runtime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var runtimeLogins = []struct{ name, group, variable string }{
	{"nusa_api_staging", "nusa_api_runtime", "NUSA_STAGING_API_DATABASE_URL"},
	{"nusa_worker_staging", "nusa_worker_runtime", "NUSA_STAGING_WORKER_DATABASE_URL"},
}

func runtimeConnection(owner, name, password string) (string, error) {
	u, err := url.Parse(owner)
	if err != nil || u.User == nil {
		return "", errors.New("invalid_staging_connection")
	}
	user := name
	if strings.HasSuffix(u.Hostname(), ".pooler.supabase.com") {
		user += "." + projectRef
	}
	u.User = url.UserPassword(user, password)
	return u.String(), nil
}

func runtimeCredentials(path, owner string) (map[string]string, bool, error) {
	values := map[string]string{}
	content, err := os.ReadFile(path)
	if err == nil {
		scanner := bufio.NewScanner(strings.NewReader(string(content)))
		for scanner.Scan() {
			key, value, ok := strings.Cut(scanner.Text(), "=")
			if ok {
				values[key] = value
			}
		}
		if scanner.Err() != nil {
			return nil, true, errors.New("runtime_private_file_invalid")
		}
		for _, login := range runtimeLogins {
			raw := values[login.variable]
			checked, checkErr := target(raw)
			u, parseErr := url.Parse(checked)
			if checkErr != nil || parseErr != nil || strings.Split(u.User.Username(), ".")[0] != login.name {
				return nil, true, errors.New("runtime_private_file_wrong_target")
			}
		}
		return values, true, nil
	}
	if !os.IsNotExist(err) {
		return nil, false, errors.New("runtime_private_file_unreadable")
	}
	for _, login := range runtimeLogins {
		password := make([]byte, 32)
		if _, err := rand.Read(password); err != nil {
			return nil, false, errors.New("runtime_random_unavailable")
		}
		values[login.variable], err = runtimeConnection(owner, login.name, base64.RawURLEncoding.EncodeToString(password))
		if err != nil {
			return nil, false, err
		}
	}
	return values, false, nil
}

func provisionRuntime(ctx context.Context, pool *pgxpool.Pool, owner string) error {
	file := os.Getenv("NUSA_STAGING_RUNTIME_ENV_PATH")
	if !filepath.IsAbs(file) || filepath.Base(file) != ".env.staging.runtime.local" {
		return errors.New("runtime_private_file_path_required")
	}
	var migrations int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM world.schema_migrations").Scan(&migrations); err != nil || migrations != 9 {
		return errors.New("runtime_requires_verified_v06_migrations")
	}
	roles, err := os.ReadFile(os.Getenv("NUSA_STAGING_RUNTIME_ROLES_SQL_PATH"))
	if err != nil {
		return errors.New("runtime_role_definition_unavailable")
	}
	values, existed, err := runtimeCredentials(file, owner)
	if err != nil {
		return err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return errors.New("runtime_transaction_unavailable")
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err = tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(67260302)").Scan(&locked); err != nil || !locked {
		return errors.New("runtime_provision_already_running")
	}
	for _, login := range runtimeLogins {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1)", login.name).Scan(&exists); err != nil {
			return errors.New("runtime_role_check_failed")
		}
		if exists && !existed {
			return errors.New("runtime_login_exists_without_matching_private_file_no_rotation_performed")
		}
	}
	// Save generated credentials before committing roles, so a lost connection can
	// be retried without rotating or losing a newly created login password.
	if !existed {
		private, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return errors.New("runtime_private_file_create_failed")
		}
		for _, login := range runtimeLogins {
			if _, err = fmt.Fprintf(private, "%s=%s\n", login.variable, values[login.variable]); err != nil {
				private.Close()
				return errors.New("runtime_private_file_write_failed")
			}
		}
		if err = private.Sync(); err != nil {
			private.Close()
			return errors.New("runtime_private_file_write_failed")
		}
		if err = private.Close(); err != nil {
			return errors.New("runtime_private_file_write_failed")
		}
	}
	if _, err = tx.Exec(ctx, string(roles)); err != nil {
		return errors.New("runtime_group_provision_failed")
	}
	for _, login := range runtimeLogins {
		u, _ := url.Parse(values[login.variable])
		password, _ := u.User.Password()
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname=$1)", login.name).Scan(&exists); err != nil {
			return errors.New("runtime_role_check_failed")
		}
		if !exists {
			// Passwords originate from CSPRNG or the validated private file. Never
			// put this SQL (or a driver error) in logs.
			literal := "'" + strings.ReplaceAll(password, "'", "''") + "'"
			_, err = tx.Exec(ctx, "CREATE ROLE "+pgx.Identifier{login.name}.Sanitize()+" LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS PASSWORD "+literal)
			if err != nil {
				return errors.New("runtime_login_create_failed")
			}
		}
		if _, err = tx.Exec(ctx, "GRANT "+pgx.Identifier{login.group}.Sanitize()+" TO "+pgx.Identifier{login.name}.Sanitize()); err != nil {
			return errors.New("runtime_group_assignment_failed")
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return errors.New("runtime_commit_not_confirmed_retry_with_saved_private_file")
	}
	for _, login := range runtimeLogins {
		check, err := pgxpool.ParseConfig(values[login.variable])
		if err != nil {
			return errors.New("runtime_login_verification_failed")
		}
		check.MaxConns = 1
		check.ConnConfig.ConnectTimeout = 10 * time.Second
		client, err := pgxpool.NewWithConfig(ctx, check)
		if err != nil {
			return errors.New("runtime_login_verification_failed")
		}
		var elevated, gameRead, authRead bool
		err = client.QueryRow(ctx, `SELECT rolsuper OR rolcreatedb OR rolcreaterole OR rolreplication OR rolbypassrls OR has_schema_privilege(current_user,'world','CREATE'), has_table_privilege(current_user,'game.characters','SELECT'), has_table_privilege(current_user,(SELECT c.oid FROM pg_class c JOIN pg_namespace n ON c.relnamespace=n.oid WHERE n.nspname='auth' AND c.relname='users'),'SELECT') FROM pg_roles WHERE rolname=current_user`).Scan(&elevated, &gameRead, &authRead)
		client.Close()
		if err != nil || elevated || !gameRead || authRead {
			return errors.New("runtime_access_verification_failed_roles_may_exist_review_before_deploy")
		}
		app, err := runtime.Open(ctx, runtime.Config{Mode: "production", DatabaseURL: values[login.variable], Origins: "https://nusa-staging.invalid"}, false)
		if err != nil {
			return errors.New("runtime_startup_verification_failed_roles_exist_review_before_deploy")
		}
		_, err = app.Economy.Inspector(ctx)
		app.Repo.Close()
		if err != nil {
			return errors.New("runtime_inspector_verification_failed")
		}
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"phase": "staging_runtime_provisioned", "project_ref": projectRef, "runtime_logins": []string{"nusa_api_staging", "nusa_worker_staging"}, "owner_runtime": false, "auth_users_read": false, "private_file_saved": true, "password_rotation": false, "runtime_startup_verified": true, "checked_at": time.Now().UTC()})
}
