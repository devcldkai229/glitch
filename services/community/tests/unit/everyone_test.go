package unit

import (
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// EveryMemberHas decides what a public AI answer may cite: one member or role
// shut out of a channel must be enough to say no.
func TestEveryMemberHas(t *testing.T) {
	everyone, mod := uuid.New(), uuid.New()
	read := role.PermissionSet{}.With(role.BitViewChannel, role.BitReadHistory)
	view := role.PermissionSet{}.With(role.BitViewChannel)
	none := role.PermissionSet{}
	base := []role.EvalRole{{ID: mod, Allow: role.AllBits}, {ID: everyone, IsDefault: true, Allow: read}}
	ch := func(visibility, state string) role.ChannelEval {
		return role.ChannelEval{ID: uuid.New(), Visibility: visibility, State: state, ChannelType: "TEXT"}
	}
	ov := func(kind string, id uuid.UUID, allow, deny role.PermissionSet) role.ChannelOverride {
		return role.ChannelOverride{PrincipalType: kind, PrincipalID: id, Allow: allow, Deny: deny}
	}

	cases := []struct {
		name  string
		roles []role.EvalRole
		ch    role.ChannelEval
		over  []role.ChannelOverride
		need  role.PermissionSet
		want  bool
	}{
		{"open channel", base, ch("INHERIT", "ACTIVE"), nil, read, true},
		{"archived is still readable", base, ch("PUBLIC", "ARCHIVED"), nil, read, true},
		{"unrelated deny", base, ch("INHERIT", "ACTIVE"), []role.ChannelOverride{ov("ROLE", everyone, none, role.PermissionSet{}.With(role.BitSendMessages))}, read, true},
		{"private opened to everyone", base, ch("PRIVATE", "ACTIVE"), []role.ChannelOverride{ov("ROLE", everyone, view, none)}, read, true},
		{"history granted by the channel", []role.EvalRole{{ID: everyone, IsDefault: true, Allow: view}}, ch("INHERIT", "ACTIVE"),
			[]role.ChannelOverride{ov("ROLE", everyone, role.PermissionSet{}.With(role.BitReadHistory), none)}, read, true},

		{"private", base, ch("PRIVATE", "ACTIVE"), nil, read, false},
		{"private opened to a role", base, ch("PRIVATE", "ACTIVE"), []role.ChannelOverride{ov("ROLE", mod, view, none)}, read, false},
		{"everyone denied", base, ch("INHERIT", "ACTIVE"), []role.ChannelOverride{ov("ROLE", everyone, none, view)}, read, false},
		{"one role denied", base, ch("INHERIT", "ACTIVE"), []role.ChannelOverride{ov("ROLE", mod, none, view)}, read, false},
		{"one member denied history", base, ch("INHERIT", "ACTIVE"), []role.ChannelOverride{ov("MEMBER", uuid.New(), none, role.PermissionSet{}.With(role.BitReadHistory))}, read, false},
		{"a role denies it everywhere", []role.EvalRole{{ID: mod, Deny: view}, {ID: everyone, IsDefault: true, Allow: read}}, ch("INHERIT", "ACTIVE"), nil, read, false},
		{"default role cannot read history", []role.EvalRole{{ID: everyone, IsDefault: true, Allow: view}}, ch("INHERIT", "ACTIVE"), nil, read, false},
		{"no default role", []role.EvalRole{{ID: mod, Allow: role.AllBits}}, ch("INHERIT", "ACTIVE"), nil, read, false},
		{"deleted", base, ch("INHERIT", "DELETED"), nil, read, false},
		{"unknown visibility", base, ch("", "ACTIVE"), nil, read, false},
		{"nothing asked", base, ch("INHERIT", "ACTIVE"), nil, none, false},
	}
	for _, c := range cases {
		if got := role.EveryMemberHas(c.roles, c.ch, c.over, c.need); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
