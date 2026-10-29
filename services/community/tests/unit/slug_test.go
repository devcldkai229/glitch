package unit_test

import (
	"strings"
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/community"
)

func TestNormalizeSlug(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"My-Community", "my-community", false},
		{"  Hello_World  ", "hello-world", false},
		{"ab", "ab", false},
		{"a", "", true},
		{"", "", true},
		{strings.Repeat("a", 81), "", true},
		{"Bad!", "", true},
	}
	for _, tc := range cases {
		got, err := community.NormalizeSlug(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("%q: expected error", tc.in)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%q: got %q err=%v want %q", tc.in, got, err, tc.want)
		}
	}
}
