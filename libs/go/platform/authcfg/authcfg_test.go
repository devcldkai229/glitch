package authcfg

import (
	"errors"
	"testing"
)

func TestValidate(t *testing.T) {
	t.Parallel()
	ok := Settings{Issuer: "https://auth.glitch.local", ClientID: "glitch-web", JWKSURL: "http://localhost:8081/.well-known/jwks.json"}
	cases := []struct {
		name string
		mod  func(*Settings)
		bad  bool
	}{
		{"dev ok", func(*Settings) {}, false},
		{"docker host ok", func(s *Settings) { s.JWKSURL = "http://host.docker.internal:8081/.well-known/jwks.json" }, false},
		{"container name ok", func(s *Settings) { s.JWKSURL = "http://identity:8081/.well-known/jwks.json" }, false},
		{"https anywhere ok", func(s *Settings) { s.JWKSURL = "https://id.example.com/.well-known/jwks.json" }, false},
		{"http issuer", func(s *Settings) { s.Issuer = "http://auth.glitch.local" }, true},
		{"empty issuer", func(s *Settings) { s.Issuer = "" }, true},
		{"issuer with query", func(s *Settings) { s.Issuer = "https://auth.glitch.local?x=1" }, true},
		{"no client", func(s *Settings) { s.ClientID = "" }, true},
		{"http remote jwks", func(s *Settings) { s.JWKSURL = "http://evil.example.com/jwks.json" }, true},
		{"ftp jwks", func(s *Settings) { s.JWKSURL = "ftp://localhost/jwks.json" }, true},
		{"relative jwks", func(s *Settings) { s.JWKSURL = "/jwks.json" }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := ok
			tc.mod(&s)
			err := s.Validate()
			if tc.bad != (err != nil) {
				t.Fatalf("bad=%v err=%v", tc.bad, err)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Fatalf("err not ErrInvalid: %v", err)
			}
		})
	}
}
