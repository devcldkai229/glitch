package unit

import (
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/devcldkai229/glitch/services/community/internal/ports"
	"github.com/google/uuid"
)

// The structure is shared by every member, so narrowing it must give each one
// their own roles and overrides and leave the shared copy untouched.
func TestStructureTreeKeepsOnlyWhatAppliesToTheMember(t *testing.T) {
	everyone, mod, vip, me, other, ch := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	st := ports.ChannelStructure{
		Found: true,
		Roles: []role.EvalRole{{ID: mod}, {ID: vip}, {ID: everyone, IsDefault: true}},
		Overrides: []ports.TreeOverrideRow{
			{ChannelID: ch, PrincipalType: "ROLE", PrincipalID: everyone},
			{ChannelID: ch, PrincipalType: "ROLE", PrincipalID: mod},
			{ChannelID: ch, PrincipalType: "ROLE", PrincipalID: vip},
			{ChannelID: ch, PrincipalType: "MEMBER", PrincipalID: me},
			{ChannelID: ch, PrincipalType: "MEMBER", PrincipalID: other},
			{ChannelID: ch, PrincipalType: "MEMBER", PrincipalID: uuid.Nil},
		},
	}
	principals := func(tr ports.ChannelTreeData) map[uuid.UUID]bool {
		out := map[uuid.UUID]bool{}
		for _, o := range tr.Overrides {
			out[o.PrincipalID] = true
		}
		return out
	}

	member := st.Tree(ports.MemberSlice{MembershipID: me, Status: "ACTIVE", RoleIDs: []uuid.UUID{vip}})
	if len(member.Roles) != 2 || member.Roles[0].ID != vip || member.Roles[1].ID != everyone {
		t.Errorf("roles = %+v, want vip and everyone in priority order", member.Roles)
	}
	if p := principals(member); len(p) != 3 || !p[everyone] || !p[vip] || !p[me] {
		t.Errorf("overrides = %v", p)
	}
	stranger := st.Tree(ports.MemberSlice{})
	if p := principals(stranger); len(p) != 1 || !p[everyone] || stranger.MemberStatus != "" {
		t.Errorf("stranger got %v, status %q", p, stranger.MemberStatus)
	}
	if len(st.Roles) != 3 || len(st.Overrides) != 6 {
		t.Error("the shared structure was modified")
	}
	if (ports.ChannelStructure{}).Tree(ports.MemberSlice{}).Found {
		t.Error("a missing community must stay missing")
	}
}
