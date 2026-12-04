// Package accountmigrate moves accounts that lived in AWS Cognito into
// Identity's own tables (GL-ADR-065). Each account keeps its Cognito sub as
// auth_accounts.id, so the token subject, user_profiles.oidc_subject and every
// stable user reference stay the same; profiles only change oidc_issuer.
//
// Everything runs in one transaction on the local database: COPY into a
// temporary table, INSERT ... ON CONFLICT DO NOTHING into auth_accounts, then
// UPDATE user_profiles. Running it again changes nothing.
package accountmigrate

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Account is one account to create.
type Account struct {
	Email string
	// Sub is the Cognito sub; it becomes auth_accounts.id and the token subject.
	Sub uuid.UUID
	// ProfileID is the user_profiles.id when known (demo accounts); otherwise
	// the profile is found by (Cognito issuer, sub).
	ProfileID *uuid.UUID
	// WithPassword: demo accounts share one password hash; real accounts get
	// none and sign in again with "forgot password" or Google.
	WithPassword bool
}

// Plan is the validated input.
type Plan struct {
	Accounts []Account
	// Skipped counts input lines that could not be used, by reason.
	Skipped map[string]int
}

// Counts reports what Apply did (or would do).
type Counts struct {
	Input            int
	AccountsCreated  int64
	AccountsExisting int64
	EmailConflicts   int64 // email already used by another account id
	ProfilesUpdated  int64
	ProfilesMissing  int64 // account without a profile (fine: onboarding creates it)
	CognitoLeft      int64 // profiles still on a Cognito issuer after the run
}

type subLine struct {
	Email string `json:"email"`
	Sub   string `json:"sub"`
}

type demoLine struct {
	Email  string `json:"email"`
	UserID string `json:"user_id"`
}

// Load builds the plan. subsPath: JSONL {email, sub} of demo accounts;
// demoPath: JSON array {email, user_id}; realPath (optional): JSONL
// {email, sub} of real accounts (no password).
func Load(subsPath, demoPath, realPath string) (Plan, error) {
	p := Plan{Skipped: map[string]int{}}
	profileByEmail := map[string]uuid.UUID{}
	if demoPath != "" {
		raw, err := os.ReadFile(demoPath)
		if err != nil {
			return p, fmt.Errorf("accountmigrate: read %s: %w", demoPath, err)
		}
		var rows []demoLine
		if err := json.Unmarshal(raw, &rows); err != nil {
			return p, fmt.Errorf("accountmigrate: parse %s: %w", demoPath, err)
		}
		for _, r := range rows {
			id, err := uuid.Parse(r.UserID)
			if err != nil || r.Email == "" {
				continue
			}
			profileByEmail[normalize(r.Email)] = id
		}
	}
	seenEmail := map[string]bool{}
	seenSub := map[uuid.UUID]bool{}
	add := func(l subLine, withPassword bool) {
		email := normalize(l.Email)
		sub, err := uuid.Parse(strings.TrimSpace(l.Sub))
		switch {
		case !validEmail(email):
			p.Skipped["bad_email"]++
			return
		case err != nil:
			p.Skipped["bad_sub"]++
			return
		case seenEmail[email] || seenSub[sub]:
			p.Skipped["duplicate"]++
			return
		}
		seenEmail[email], seenSub[sub] = true, true
		a := Account{Email: email, Sub: sub, WithPassword: withPassword}
		if id, ok := profileByEmail[email]; ok {
			a.ProfileID = &id
		}
		p.Accounts = append(p.Accounts, a)
	}
	if subsPath != "" {
		if err := readJSONL(subsPath, func(l subLine) { add(l, true) }); err != nil {
			return p, err
		}
	}
	if realPath != "" {
		if err := readJSONL(realPath, func(l subLine) { add(l, false) }); err != nil {
			return p, err
		}
	}
	return p, nil
}

func readJSONL(path string, fn func(subLine)) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("accountmigrate: open %s: %w", path, err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var l subLine
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			fn(subLine{}) // counted as bad_email
			continue
		}
		fn(l)
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("accountmigrate: read %s: %w", path, err)
	}
	return nil
}

func normalize(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

func validEmail(e string) bool {
	at := strings.LastIndexByte(e, '@')
	return at > 0 && at < len(e)-3 && len(e) <= 254 && !strings.ContainsAny(e, " \t\r\n")
}

// RequireLocal refuses any database that is not on this machine.
func RequireLocal(dsn string) error {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return errors.New("accountmigrate: DATABASE_URL must be a postgres:// URL")
	}
	host := u.Hostname()
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("accountmigrate: refusing non-local database host %q (local only)", host)
}

// Options for Apply.
type Options struct {
	NewIssuer     string // AUTH_ISSUER, e.g. https://auth.glitch.local
	PasswordHash  string // argon2id hash shared by demo accounts (empty: no password)
	Now           time.Time
	DryRun        bool // run everything, then roll back
	CognitoPrefix string
}

const defaultCognitoPrefix = "https://cognito-idp."

// Apply creates the accounts and repoints their profiles in one transaction.
func Apply(ctx context.Context, pool *pgxpool.Pool, p Plan, o Options) (Counts, error) {
	c := Counts{Input: len(p.Accounts)}
	if o.NewIssuer == "" || strings.HasPrefix(o.NewIssuer, defaultCognitoPrefix) {
		return c, errors.New("accountmigrate: the new issuer is required and must not be Cognito")
	}
	prefix := o.CognitoPrefix
	if prefix == "" {
		prefix = defaultCognitoPrefix
	}
	if o.Now.IsZero() {
		o.Now = time.Now().UTC()
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return c, fmt.Errorf("accountmigrate: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE migrate_accounts (
		id uuid PRIMARY KEY, email text NOT NULL, profile_id uuid, with_password boolean NOT NULL) ON COMMIT DROP`); err != nil {
		return c, fmt.Errorf("accountmigrate: temp table: %w", err)
	}
	rows := make([][]any, 0, len(p.Accounts))
	for _, a := range p.Accounts {
		var pid any
		if a.ProfileID != nil {
			pid = *a.ProfileID
		}
		rows = append(rows, []any{a.Sub, a.Email, pid, a.WithPassword})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"migrate_accounts"},
		[]string{"id", "email", "profile_id", "with_password"}, pgx.CopyFromRows(rows)); err != nil {
		return c, fmt.Errorf("accountmigrate: copy: %w", err)
	}

	// Email taken by a different account id: never overwrite, report.
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM migrate_accounts m
		JOIN identity.auth_accounts a ON a.email_normalized = m.email AND a.id <> m.id`).Scan(&c.EmailConflicts); err != nil {
		return c, fmt.Errorf("accountmigrate: conflicts: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM migrate_accounts m
		JOIN identity.auth_accounts a ON a.id = m.id`).Scan(&c.AccountsExisting); err != nil {
		return c, fmt.Errorf("accountmigrate: existing: %w", err)
	}
	var hash any
	if o.PasswordHash != "" {
		hash = o.PasswordHash
	}
	tag, err := tx.Exec(ctx, `INSERT INTO identity.auth_accounts
		(id, email, email_normalized, password_hash, password_changed_at, email_verified_at, status, created_at, updated_at)
		SELECT m.id, m.email, m.email,
		       CASE WHEN m.with_password THEN $1::text END,
		       CASE WHEN m.with_password AND $1::text IS NOT NULL THEN $2::timestamptz END,
		       $2, 'ACTIVE', $2, $2
		FROM migrate_accounts m
		WHERE NOT EXISTS (SELECT 1 FROM identity.auth_accounts a WHERE a.email_normalized = m.email AND a.id <> m.id)
		ON CONFLICT DO NOTHING`, hash, o.Now)
	if err != nil {
		return c, fmt.Errorf("accountmigrate: insert accounts: %w", err)
	}
	c.AccountsCreated = tag.RowsAffected()

	// Demo profiles are found by id; others by (Cognito issuer, sub).
	tag, err = tx.Exec(ctx, `UPDATE identity.user_profiles p
		SET oidc_issuer = $1, oidc_subject = m.id::text, updated_at = $2, version = p.version + 1
		FROM migrate_accounts m
		WHERE (p.id = m.profile_id OR (m.profile_id IS NULL AND p.oidc_subject = m.id::text AND p.oidc_issuer LIKE $3 || '%'))
		  AND (p.oidc_issuer <> $1 OR p.oidc_subject <> m.id::text)`, o.NewIssuer, o.Now, prefix)
	if err != nil {
		return c, fmt.Errorf("accountmigrate: update profiles: %w", err)
	}
	c.ProfilesUpdated = tag.RowsAffected()
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM migrate_accounts m
		WHERE NOT EXISTS (SELECT 1 FROM identity.user_profiles p WHERE p.oidc_issuer = $1 AND p.oidc_subject = m.id::text)`,
		o.NewIssuer).Scan(&c.ProfilesMissing); err != nil {
		return c, fmt.Errorf("accountmigrate: missing profiles: %w", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM identity.user_profiles WHERE oidc_issuer LIKE $1 || '%'`, prefix).
		Scan(&c.CognitoLeft); err != nil {
		return c, fmt.Errorf("accountmigrate: cognito left: %w", err)
	}
	if o.DryRun {
		return c, nil // deferred rollback
	}
	if err := tx.Commit(ctx); err != nil {
		return c, fmt.Errorf("accountmigrate: commit: %w", err)
	}
	return c, nil
}

// Revert points the plan's profiles back at the Cognito issuer and deletes
// the accounts the plan created (with their refresh tokens and codes). For
// undoing a run before Cognito is destroyed; afterwards there is nothing to
// return to.
func Revert(ctx context.Context, pool *pgxpool.Pool, p Plan, newIssuer, cognitoIssuer string) (profiles, accounts int64, err error) {
	if !strings.HasPrefix(cognitoIssuer, defaultCognitoPrefix) {
		return 0, 0, errors.New("accountmigrate: --cognito-issuer must be the old https://cognito-idp... issuer")
	}
	ids := make([]uuid.UUID, 0, len(p.Accounts))
	for _, a := range p.Accounts {
		ids = append(ids, a.Sub)
	}
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE identity.user_profiles SET oidc_issuer = $2, updated_at = now(), version = version + 1
			WHERE oidc_issuer = $1 AND oidc_subject = ANY($3::text[])`, newIssuer, cognitoIssuer, uuidStrings(ids))
		if err != nil {
			return fmt.Errorf("accountmigrate: revert profiles: %w", err)
		}
		profiles = tag.RowsAffected()
		tag, err = tx.Exec(ctx, `DELETE FROM identity.auth_accounts WHERE id = ANY($1::uuid[])`, ids)
		if err != nil {
			return fmt.Errorf("accountmigrate: revert accounts: %w", err)
		}
		accounts = tag.RowsAffected()
		return nil
	})
	return profiles, accounts, err
}

func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
