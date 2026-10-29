package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

func TestCanModerate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name                    string
		actorOwner, targetOwner bool
		actorTop, targetTop     int
		want                    bool
	}{
		{"owner_on_member", true, false, 0, 10, true},
		{"owner_on_owner", true, true, 0, 0, false},
		{"equal_deny", false, false, 5, 5, false},
		{"lower_deny", false, false, 3, 5, false},
		{"higher_allow", false, false, 10, 5, true},
		{"member_on_owner", false, true, 100, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := role.CanModerate(tc.actorOwner, tc.actorTop, tc.targetTop, tc.targetOwner)
			if got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

func TestTopPriority(t *testing.T) {
	t.Parallel()
	if role.TopPriority(nil) != 0 {
		t.Fatal("empty")
	}
	roles := []role.EvalRole{
		{ID: uuid.Must(uuid.NewV7()), Priority: 0, IsDefault: true},
		{ID: uuid.Must(uuid.NewV7()), Priority: 50},
		{ID: uuid.Must(uuid.NewV7()), Priority: 20},
	}
	if role.TopPriority(roles) != 50 {
		t.Fatalf("got %d", role.TopPriority(roles))
	}
}
