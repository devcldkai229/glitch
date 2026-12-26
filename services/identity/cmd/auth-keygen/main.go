// Command auth-keygen creates Identity's RS256 signing key (GL-ADR-065).
//
//	go run ./cmd/auth-keygen                 # writes %USERPROFILE%\.glitch\auth\signing-<date>.pem
//	go run ./cmd/auth-keygen -out <file>
//
// The key is written with mode 0600 outside the repository and is never
// printed; the command prints only the path and the key id. It refuses to
// overwrite an existing file. To rotate: generate a new key, point
// AUTH_SIGNING_KEY_FILE at it and list the old file in AUTH_PREVIOUS_KEY_FILES
// until every token signed with it has expired (access TTL, 15 minutes).
//
// The ops realm (GL-ADR-068) uses keys of its own:
//
//	go run ./cmd/auth-keygen -out <home>/.glitch/auth/ops-signing-<date>.pem   (AUTH_OPS_SIGNING_KEY_FILE)
//	go run ./cmd/auth-keygen -aes -out <home>/.glitch/auth/ops-mfa-<date>.b64  (AUTH_OPS_MFA_KEY_FILE, 32 bytes base64)
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/devcldkai229/glitch/services/identity/internal/adapters/outbound/localauth"
)

func main() {
	out := flag.String("out", "", "output file (default: ~/.glitch/auth/signing-<date>.pem)")
	bits := flag.Int("bits", 3072, "RSA key size (2048..4096)")
	aesKey := flag.Bool("aes", false, "write a 32-byte AES-256 key (base64) instead of an RSA key; needs -out")
	flag.Parse()
	if *aesKey {
		writeAES(*out)
		return
	}
	if *bits < 2048 || *bits > 4096 {
		fail("bits must be 2048..4096")
	}
	path := *out
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fail("home dir: %v", err)
		}
		path = filepath.Join(home, ".glitch", "auth", "signing-"+time.Now().UTC().Format("20060102")+".pem")
	}
	if _, err := os.Stat(path); err == nil {
		fail("%s already exists; refusing to overwrite", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fail("mkdir: %v", err)
	}
	k, err := rsa.GenerateKey(rand.Reader, *bits)
	if err != nil {
		fail("generate: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		fail("marshal: %v", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fail("create: %v", err)
	}
	if err := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der}); err != nil {
		_ = f.Close()
		fail("write: %v", err)
	}
	if err := f.Close(); err != nil {
		fail("close: %v", err)
	}
	fmt.Printf("signing key written: %s\nkid: %s\nset AUTH_SIGNING_KEY_FILE=%s\n", path, localauth.KeyID(&k.PublicKey), path)
}

// writeAES writes a random AES-256 key, base64, mode 0600; never printed.
func writeAES(path string) {
	if path == "" {
		fail("-aes needs -out")
	}
	if _, err := os.Stat(path); err == nil {
		fail("%s already exists; refusing to overwrite", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		fail("mkdir: %v", err)
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		fail("generate: %v", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fail("create: %v", err)
	}
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(k) + "\n"); err != nil {
		_ = f.Close()
		fail("write: %v", err)
	}
	if err := f.Close(); err != nil {
		fail("close: %v", err)
	}
	fmt.Printf("AES key written: %s\nset AUTH_OPS_MFA_KEY_FILE=%s\n", path, path)
}

func fail(format string, a ...any) {
	fmt.Fprintf(os.Stderr, "auth-keygen: "+format+"\n", a...)
	os.Exit(1)
}
