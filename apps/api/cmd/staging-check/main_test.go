package main

import (
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestConnectionFailureNeverIncludesCredentialBearingDriverMessage(t *testing.T) {
	for input, expected := range map[string]string{
		"postgresql://user:fixture-private@host password authentication failed":       "staging_password_or_login_rejected",
		"failed to verify certificate: x509: certificate signed by unknown authority": "staging_tls_root_untrusted",
		"postgresql://user:fixture-private@host unknown driver failure":               "staging_connect_failed_check_network_tls_and_credentials",
	} {
		if got := connectionFailure(errors.New(input)).Error(); got != expected {
			t.Fatal("unsafe or wrong diagnostic", got)
		}
	}
}

func TestRuntimeCredentialsGenerateIndependentPasswordsAndReuseSavedFile(t *testing.T) {
	owner := "postgresql://postgres." + projectRef + ":fixture-owner@aws-0-eu-west-1.pooler.supabase.com:5432/postgres?sslmode=verify-full"
	file := filepath.Join(t.TempDir(), ".env.staging.runtime.local")
	values, existed, err := runtimeCredentials(file, owner)
	if err != nil || existed {
		t.Fatal("credential generation failed")
	}
	var previous string
	content := ""
	for _, login := range runtimeLogins {
		u, err := url.Parse(values[login.variable])
		if err != nil {
			t.Fatal("invalid runtime URL")
		}
		password, _ := u.User.Password()
		if len(password) < 40 || password == previous || password == "fixture-owner" || u.User.Username() != login.name+"."+projectRef || u.Query().Get("sslmode") != "verify-full" {
			t.Fatal("runtime credentials lack separation or TLS")
		}
		previous = password
		content += login.variable + "=" + values[login.variable] + "\n"
	}
	if err := os.WriteFile(file, []byte(content), 0600); err != nil {
		t.Fatal("fixture save failed")
	}
	resumed, existed, err := runtimeCredentials(file, owner)
	if err != nil || !existed {
		t.Fatal("saved credentials unavailable")
	}
	for key, value := range values {
		if resumed[key] != value {
			t.Fatal("retry rotated credentials")
		}
	}
}

func TestRuntimeCredentialsRejectSavedOwnerOrForeignProject(t *testing.T) {
	owner := "postgresql://postgres." + projectRef + ":fixture-owner@aws-0-eu-west-1.pooler.supabase.com:5432/postgres"
	for _, saved := range []string{owner, "postgresql://nusa_api_staging.other:fixture@aws-0-eu-west-1.pooler.supabase.com:5432/postgres"} {
		file := filepath.Join(t.TempDir(), ".env.staging.runtime.local")
		if err := os.WriteFile(file, []byte("NUSA_STAGING_API_DATABASE_URL="+saved+"\nNUSA_STAGING_WORKER_DATABASE_URL="+saved), 0600); err != nil {
			t.Fatal("fixture save failed")
		}
		if _, _, err := runtimeCredentials(file, owner); err == nil {
			t.Fatal("unsafe saved login accepted")
		}
	}
}

func TestTargetStagingRejectsUnintendedDestinationsAndRequiresPassword(t *testing.T) {
	for _, raw := range []string{"", "postgresql://postgres:[YOUR-PASSWORD]@db." + projectRef + ".supabase.co/postgres", "postgresql://postgres:fixture@localhost/nusa_world", "postgresql://postgres.otherproject:fixture@aws-0-eu-west-1.pooler.supabase.com:5432/postgres", "postgresql://postgres:fixture@db.otherproject.supabase.co/postgres", "postgresql://postgres:fixture@db." + projectRef + ".supabase.co/another_database"} {
		if _, err := target(raw); err == nil {
			t.Fatal("unintended or incomplete target accepted")
		}
	}
}
func TestTargetStagingPreservesEncodedPasswordAndRequiresCertificateVerification(t *testing.T) {
	raw := "postgresql://postgres." + projectRef + ":fixture%23%40%25@aws-0-eu-west-1.pooler.supabase.com:5432/postgres?sslmode=disable"
	value, err := target(raw)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(value)
	if err != nil {
		t.Fatal("unexpected URL parse failure")
	}
	password, _ := u.User.Password()
	if password != "fixture#@%" || u.Query().Get("sslmode") != "verify-full" {
		t.Fatal("password encoding or TLS guard changed")
	}
}
