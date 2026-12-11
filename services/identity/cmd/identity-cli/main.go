// Command identity-cli holds owner-only staff operations that must never be
// HTTP routes (GL-ADR-068, contracts/ops/identity-ops.md). Run it on the
// database host with the Identity environment loaded.
//
//	identity-cli staff bootstrap -email <e> -display-name <n> [-linked-user <user id>]
//	    Creates an INVITED PLATFORM_ADMIN while fewer than 2 live admins exist
//	    and prints the invite token once. Needs DATABASE_URL.
//	identity-cli staff enroll-totp
//	    Accepts an invite: asks for the invite token and a password (not
//	    echoed), prints the otpauth:// URI once for an authenticator app, asks
//	    for the first code and prints the recovery codes once.
//	    Needs DATABASE_URL and AUTH_OPS_MFA_KEY_FILE.
//	identity-cli staff suspend -email <e> -note <why> [-allow-last-admin]
//	    Emergency stop (a compromised account): suspends the account, ends all
//	    its sessions, voids its tickets and cancels its pending approval
//	    requests, at once and without an approval. Needs DATABASE_URL.
//
// Nothing secret is logged or written to a file.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/postgres"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffbootstrap"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffenrol"
	"github.com/devcldkai229/glitch/services/identity/internal/application/staffsuspend"
	"github.com/devcldkai229/glitch/services/identity/internal/platform/secretbox"
	"github.com/google/uuid"
	"golang.org/x/term"
)

func main() {
	if len(os.Args) < 3 || os.Args[1] != "staff" {
		usage()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	switch os.Args[2] {
	case "bootstrap":
		bootstrap(ctx, os.Args[3:])
	case "enroll-totp":
		enroll(ctx)
	case "suspend":
		suspend(ctx, os.Args[3:])
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: identity-cli staff bootstrap -email <e> -display-name <n> [-linked-user <id>]\n       identity-cli staff enroll-totp\n       identity-cli staff suspend -email <e> -note <why> [-allow-last-admin]")
	os.Exit(2)
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "identity-cli: "+format+"\n", a...)
	os.Exit(1)
}

func openDB(ctx context.Context) *postgres.DB {
	url := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if url == "" {
		fail("DATABASE_URL is required")
	}
	db, err := postgres.Open(ctx, postgres.OpenConfig{DatabaseURL: url, MaxConns: 2})
	if err != nil {
		fail("database: %v", err)
	}
	return db
}

func bootstrap(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("bootstrap", flag.ExitOnError)
	email := fs.String("email", "", "staff email")
	name := fs.String("display-name", "", "display name (1-64 characters)")
	linked := fs.String("linked-user", "", "user_profiles.id of this person's user account, if any")
	_ = fs.Parse(args)
	in := staffbootstrap.Input{Email: strings.TrimSpace(*email), DisplayName: strings.TrimSpace(*name)}
	if *linked != "" {
		id, err := uuid.Parse(*linked)
		if err != nil {
			fail("-linked-user must be a UUID")
		}
		in.LinkedUserID = &id
	}
	db := openDB(ctx)
	defer db.Close()
	out, err := (&staffbootstrap.Handler{Store: postgres.NewStaffRepo(db)}).Handle(ctx, in)
	if err != nil {
		fail("%v", err)
	}
	fmt.Printf("staff id: %s\ninvite expires: %s\ninvite token (shown once; hand it over out of band):\n%s\n",
		out.StaffID, out.ExpiresAt.UTC().Format(time.RFC3339), out.InviteToken)
}

func suspend(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("suspend", flag.ExitOnError)
	email := fs.String("email", "", "staff email")
	note := fs.String("note", "", "why (10-500 characters, kept in the audit)")
	last := fs.Bool("allow-last-admin", false, "proceed even when no active platform admin is left")
	_ = fs.Parse(args)
	db := openDB(ctx)
	defer db.Close()
	out, err := (&staffsuspend.Handler{Store: postgres.NewStaffRepo(db)}).Handle(ctx, staffsuspend.Input{Email: *email, Note: *note, AllowLastAdmin: *last})
	if errors.Is(err, staffsuspend.ErrLastAdmin) {
		fail("%v; add -allow-last-admin, then create a new admin with: identity-cli staff bootstrap", err)
	}
	if err != nil {
		fail("%v", err)
	}
	fmt.Printf("staff id: %s\nstatus: %s\nsessions revoked: %d\npending approval requests cancelled: %d\n",
		out.StaffID, out.Status, out.SessionsRevoked, out.ApprovalsCancelled)
}

func enroll(ctx context.Context) {
	keyFile := strings.TrimSpace(os.Getenv("AUTH_OPS_MFA_KEY_FILE"))
	box, err := secretbox.FromFile(keyFile)
	if err != nil {
		fail("AUTH_OPS_MFA_KEY_FILE: %v", err)
	}
	token := secret("invite token: ")
	pw := secret("new password (12+ characters, upper, lower, digit): ")
	if secret("repeat password: ") != pw {
		fail("passwords differ")
	}
	db := openDB(ctx)
	defer db.Close()
	hasher, err := localauth.NewHasher(1)
	if err != nil {
		fail("hasher: %v", err)
	}
	svc := &staffenrol.Service{Store: postgres.NewStaffRepo(db), Hasher: hasher, Sealer: box}
	acc, err := svc.AcceptInvite(ctx, token, pw)
	pw = ""
	if err != nil {
		fail("%v", explain(err))
	}
	fmt.Printf("\nAdd this to an authenticator app (shown once, do not save it elsewhere):\n%s\n\n", acc.TOTPURI)
	for range 3 {
		code := line("first 6-digit code: ")
		codes, err := svc.Enrol(ctx, acc.EnrolmentTicket, code)
		if errors.Is(err, staffenrol.ErrInvalidCode) {
			fmt.Fprintln(os.Stderr, "code not accepted; wait for the next one")
			continue
		}
		if err != nil {
			fail("%v", explain(err))
		}
		fmt.Println("\nEnrolled. Recovery codes (shown once, each works once; keep them offline):")
		for _, c := range codes {
			fmt.Println("  " + c)
		}
		return
	}
	fail("too many wrong codes; run enroll-totp again with the same invite token")
}

func explain(err error) error {
	switch {
	case errors.Is(err, staffenrol.ErrInvalidTicket):
		return errors.New("the invite or enrolment ticket is not valid or has expired")
	case errors.Is(err, staffenrol.ErrWeakPassword):
		return errors.New("the password needs 12+ characters with upper case, lower case and a digit")
	case errors.Is(err, staffenrol.ErrConflict):
		return errors.New("this account is already enrolled or not invited")
	}
	return err
}

func secret(prompt string) string {
	fmt.Fprint(os.Stderr, prompt)
	if term.IsTerminal(int(os.Stdin.Fd())) {
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			fail("read: %v", err)
		}
		return strings.TrimSpace(string(b))
	}
	return readLine()
}

var stdin = bufio.NewReader(os.Stdin)

func line(prompt string) string {
	fmt.Fprint(os.Stderr, prompt)
	return readLine()
}

func readLine() string {
	s, err := stdin.ReadString('\n')
	if err != nil && s == "" {
		fail("read: %v", err)
	}
	return strings.TrimSpace(s)
}
