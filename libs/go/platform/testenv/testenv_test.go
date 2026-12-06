package testenv

import "testing"

func TestRequired(t *testing.T) {
	cases := []struct {
		ci, req string
		want    bool
	}{
		{"", "", false},
		{"true", "", true},
		{"TRUE", "", true},
		{"false", "", false},
		{"", "1", true},
		{"", "true", true},
		{"", "0", false},
	}
	for _, c := range cases {
		t.Setenv("CI", c.ci)
		t.Setenv("GLITCH_REQUIRE_DOCKER", c.req)
		if got := Required(); got != c.want {
			t.Errorf("CI=%q GLITCH_REQUIRE_DOCKER=%q: Required()=%v, want %v", c.ci, c.req, got, c.want)
		}
	}
}
