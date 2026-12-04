package integration_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/devcldkai229/glitch/services/identity/internal/accountmigrate"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	pgadapter "github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
)

const cognitoIss = "https://cognito-idp.ap-southeast-1.amazonaws.com/ap-southeast-1_test"

func TestAccountMigrate(t *testing.T) {
	dsn, cleanup := startPostgres(t)
	t.Cleanup(cleanup)
	migrateAndRepo(t, dsn)
	ctx := context.Background()
	db, err := pgadapter.Open(ctx, pgadapter.OpenConfig{DatabaseURL: dsn, MaxConns: 4})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	pool := db.Pool

	demoSub, realSub, conflictSub := uuid.New(), uuid.New(), uuid.New()
	demoProfile, realProfile := uuid.New(), uuid.New()
	// Demo profile bound to Cognito with its sub; real profile found by (issuer, sub).
	for _, p := range []struct {
		id      uuid.UUID
		subject string
		handle  string
	}{{demoProfile, demoSub.String(), "demo_one"}, {realProfile, realSub.String(), "real_one"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO identity.user_profiles
			(id, oidc_issuer, oidc_subject, handle, handle_normalized, display_name, status, profile_visibility)
			VALUES ($1, $2, $3, $4::text, $4::text, $4::text, 'ACTIVE', 'PUBLIC')`, p.id, cognitoIss, p.subject, p.handle); err != nil {
			t.Fatal(err)
		}
	}
	// An account already registered locally with the conflicting email.
	if _, err := pool.Exec(ctx, `INSERT INTO identity.auth_accounts (id, email, email_normalized) VALUES ($1, 'taken@demo.glitch.test', 'taken@demo.glitch.test')`, uuid.New()); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	line := func(email string, sub uuid.UUID) string {
		b, _ := json.Marshal(map[string]string{"email": email, "sub": sub.String()})
		return string(b) + "\n"
	}
	subs := write("subs.jsonl", line("Demo.One@demo.glitch.test", demoSub)+line("taken@demo.glitch.test", conflictSub)+"not json\n"+line("demo.one@demo.glitch.test", uuid.New()))
	demoJSON, _ := json.Marshal([]map[string]string{{"email": "demo.one@demo.glitch.test", "user_id": demoProfile.String()}})
	demo := write("demo.json", string(demoJSON))
	realFile := write("real.jsonl", line("person@example.com", realSub))

	plan, err := accountmigrate.Load(subs, demo, realFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Accounts) != 3 || plan.Skipped["duplicate"] != 1 || plan.Skipped["bad_email"] != 1 {
		t.Fatalf("plan: %d accounts, skipped %v", len(plan.Accounts), plan.Skipped)
	}

	h, _ := localauth.NewHasher(1)
	hash, _ := h.Hash(ctx, "Demo-Password-1")
	opts := accountmigrate.Options{NewIssuer: "https://auth.glitch.local", PasswordHash: hash, Now: time.Now().UTC()}

	// Dry run changes nothing.
	dry := opts
	dry.DryRun = true
	c, err := accountmigrate.Apply(ctx, pool, plan, dry)
	if err != nil {
		t.Fatal(err)
	}
	if c.AccountsCreated != 2 || c.EmailConflicts != 1 || c.ProfilesUpdated != 2 || c.CognitoLeft != 0 {
		t.Fatalf("dry run counts: %+v", c)
	}
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM identity.user_profiles WHERE oidc_issuer = $1`, cognitoIss).Scan(&n)
	if n != 2 {
		t.Fatalf("dry run wrote: %d profiles left on Cognito, want 2", n)
	}

	c, err = accountmigrate.Apply(ctx, pool, plan, opts)
	if err != nil {
		t.Fatal(err)
	}
	if c.AccountsCreated != 2 || c.ProfilesUpdated != 2 || c.CognitoLeft != 0 || c.EmailConflicts != 1 {
		t.Fatalf("apply counts: %+v", c)
	}

	// The demo account signs in with the shared password and its id = old sub;
	// the real account has no password.
	var demoHash, realHash *string
	var verified *time.Time
	_ = pool.QueryRow(ctx, `SELECT password_hash, email_verified_at FROM identity.auth_accounts WHERE id = $1`, demoSub).Scan(&demoHash, &verified)
	_ = pool.QueryRow(ctx, `SELECT password_hash FROM identity.auth_accounts WHERE id = $1`, realSub).Scan(&realHash)
	if demoHash == nil || verified == nil || realHash != nil {
		t.Fatalf("demo hash %v verified %v real hash %v", demoHash != nil, verified != nil, realHash != nil)
	}
	if ok, _ := h.Verify(ctx, "Demo-Password-1", *demoHash); !ok {
		t.Fatal("demo password does not verify")
	}
	var subject string
	_ = pool.QueryRow(ctx, `SELECT oidc_subject FROM identity.user_profiles WHERE id = $1 AND oidc_issuer = 'https://auth.glitch.local'`, demoProfile).Scan(&subject)
	if subject != demoSub.String() {
		t.Fatalf("demo profile subject %q", subject)
	}

	// Running again changes nothing.
	c, err = accountmigrate.Apply(ctx, pool, plan, opts)
	if err != nil {
		t.Fatal(err)
	}
	if c.AccountsCreated != 0 || c.ProfilesUpdated != 0 || c.AccountsExisting != 2 {
		t.Fatalf("second run counts: %+v", c)
	}

	// Revert: profiles back on Cognito, migrated accounts gone, the conflicting one untouched.
	profiles, accounts, err := accountmigrate.Revert(ctx, pool, plan, "https://auth.glitch.local", cognitoIss)
	if err != nil {
		t.Fatal(err)
	}
	if profiles != 2 || accounts != 2 {
		t.Fatalf("revert: %d profiles, %d accounts", profiles, accounts)
	}
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM identity.auth_accounts`).Scan(&n)
	if n != 1 {
		t.Fatalf("accounts after revert: %d", n)
	}
	if _, _, err := accountmigrate.Revert(ctx, pool, plan, "https://auth.glitch.local", "https://auth.glitch.local"); err == nil {
		t.Fatal("revert to a non-Cognito issuer must be refused")
	}
}

func TestAccountMigrateRequiresLocalDatabase(t *testing.T) {
	for dsn, ok := range map[string]bool{
		"postgres://u:p@127.0.0.1:5434/glitch":               true,
		"postgres://u:p@localhost/glitch":                    true,
		"postgres://u:p@[::1]:5432/glitch":                   true,
		"postgres://u:p@db.example.com/glitch":               false,
		"postgres://u:p@glitch.abc.rds.amazonaws.com/glitch": false,
		"mysql://u:p@127.0.0.1/glitch":                       false,
	} {
		err := accountmigrate.RequireLocal(dsn)
		if (err == nil) != ok {
			t.Errorf("%s: err=%v", strings.SplitN(dsn, "@", 2)[1], err)
		}
	}
}
