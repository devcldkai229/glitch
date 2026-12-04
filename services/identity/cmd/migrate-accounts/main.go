// Command migrate-accounts moves the accounts that lived in AWS Cognito into
// Identity's own tables (GL-ADR-071). Local database only; makes no AWS call.
//
//	go run ./cmd/migrate-accounts -subs demo-accounts-subs.jsonl -demo demo-accounts.json [-real real-users.jsonl] -dry-run
//	go run ./cmd/migrate-accounts ... (writes; demo accounts get WORLDSEED_DEMO_PASSWORD)
//	go run ./cmd/migrate-accounts ... -revert -cognito-issuer https://cognito-idp.<region>.amazonaws.com/<pool>
//
// DATABASE_URL and AUTH_ISSUER come from the environment, or from -env-file
// (only those two keys are read; nothing is printed). Without a database,
// -dry-run only counts the input files.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devcldkai229/glitch/services/identity/internal/accountmigrate"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
)

func main() {
	subs := flag.String("subs", "", "JSONL {email, sub} of demo accounts (password = WORLDSEED_DEMO_PASSWORD)")
	demo := flag.String("demo", "", "JSON array {email, user_id} of demo accounts (profile ids)")
	realPath := flag.String("real", "", "optional JSONL {email, sub} of real accounts (no password)")
	envFile := flag.String("env-file", "", "read DATABASE_URL and AUTH_ISSUER from this file")
	dryRun := flag.Bool("dry-run", false, "run in a transaction and roll back (or only count the files without a database)")
	revert := flag.Bool("revert", false, "undo: profiles back to -cognito-issuer, delete the plan's accounts")
	cognitoIssuer := flag.String("cognito-issuer", "", "old Cognito issuer (for -revert)")
	flag.Parse()
	log.SetFlags(0)

	if *subs == "" && *realPath == "" {
		log.Fatal("migrate-accounts: give -subs and/or -real")
	}
	env := map[string]string{"DATABASE_URL": os.Getenv("DATABASE_URL"), "AUTH_ISSUER": os.Getenv("AUTH_ISSUER")}
	if *envFile != "" {
		if err := readEnvFile(*envFile, env); err != nil {
			log.Fatalf("migrate-accounts: %v", err)
		}
	}
	issuer := env["AUTH_ISSUER"]
	if issuer == "" {
		issuer = "https://auth.glitch.local"
	}

	plan, err := accountmigrate.Load(*subs, *demo, *realPath)
	if err != nil {
		log.Fatal(err)
	}
	withPassword, withProfile := 0, 0
	for _, a := range plan.Accounts {
		if a.WithPassword {
			withPassword++
		}
		if a.ProfileID != nil {
			withProfile++
		}
	}
	fmt.Printf("input: %d accounts (%d demo with password, %d without; %d with a known profile id)\n",
		len(plan.Accounts), withPassword, len(plan.Accounts)-withPassword, withProfile)
	printSkipped(plan.Skipped)

	dsn := env["DATABASE_URL"]
	if dsn == "" {
		if *dryRun {
			fmt.Println("dry-run without DATABASE_URL: input counted only")
			return
		}
		log.Fatal("migrate-accounts: DATABASE_URL is required")
	}
	if err := accountmigrate.RequireLocal(dsn); err != nil {
		log.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("migrate-accounts: connect: %v", err)
	}
	defer pool.Close()

	if *revert {
		if *dryRun {
			log.Fatal("migrate-accounts: -revert has no dry-run")
		}
		profiles, accounts, err := accountmigrate.Revert(ctx, pool, plan, issuer, *cognitoIssuer)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("reverted: %d profiles back to Cognito, %d accounts deleted\n", profiles, accounts)
		return
	}

	hash := ""
	if withPassword > 0 {
		pw := os.Getenv("WORLDSEED_DEMO_PASSWORD")
		if pw == "" && !*dryRun {
			log.Fatal("migrate-accounts: WORLDSEED_DEMO_PASSWORD is required for demo accounts")
		}
		if pw != "" {
			// One argon2id hash shared by every demo account (they share the password).
			h, err := localauth.NewHasher(1)
			if err != nil {
				log.Fatal(err)
			}
			if hash, err = h.Hash(ctx, pw); err != nil {
				log.Fatalf("migrate-accounts: hash: %v", err)
			}
		}
	}

	c, err := accountmigrate.Apply(ctx, pool, plan, accountmigrate.Options{NewIssuer: issuer, PasswordHash: hash, DryRun: *dryRun})
	if err != nil {
		log.Fatal(err)
	}
	mode := "applied"
	if *dryRun {
		mode = "dry-run (rolled back)"
	}
	fmt.Printf("%s: accounts created %d, already there %d, email conflicts %d; profiles repointed %d, accounts without profile %d; profiles still on Cognito %d\n",
		mode, c.AccountsCreated, c.AccountsExisting, c.EmailConflicts, c.ProfilesUpdated, c.ProfilesMissing, c.CognitoLeft)
}

func printSkipped(m map[string]int) {
	if len(m) == 0 {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("skipped %s: %d\n", k, m[k])
	}
}

// readEnvFile fills only the keys already present in want.
func readEnvFile(path string, want map[string]string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open env file: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if _, wanted := want[k]; wanted && want[k] == "" {
			want[k] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return sc.Err()
}
