package unit_test

import (
	"testing"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

func TestEvaluateBase_TruthTable(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	stranger := uuid.Must(uuid.NewV7())

	everyone := role.RoleBits{Allow: role.EveryoneDefaultAllow}

	t.Run("non_member_deny", func(t *testing.T) {
		got := role.EvaluateBase(owner, stranger, nil)
		if got.Has(role.BitViewChannel) {
			t.Fatal("stranger with no roles should have no bits")
		}
	})

	t.Run("owner_all", func(t *testing.T) {
		got := role.EvaluateBase(owner, owner, nil)
		if !got.Has(role.BitAdministrator) || !got.Has(role.BitManageCommunity) {
			t.Fatalf("owner should have all bits: %#v", got)
		}
	})

	t.Run("everyone_or_grants", func(t *testing.T) {
		got := role.EvaluateBase(owner, member, []role.RoleBits{everyone})
		if !got.Has(role.BitViewChannel) || !got.Has(role.BitSendMessages) {
			t.Fatal("everyone defaults missing")
		}
		if got.Has(role.BitManageCommunity) {
			t.Fatal("everyone should not have MANAGE_COMMUNITY")
		}
	})

	t.Run("deny_wins", func(t *testing.T) {
		muted := role.RoleBits{
			Allow: role.PermissionSet{},
			Deny:  role.PermissionSet{}.With(role.BitSendMessages),
		}
		got := role.EvaluateBase(owner, member, []role.RoleBits{everyone, muted})
		if got.Has(role.BitSendMessages) {
			t.Fatal("deny should win over allow")
		}
		if !got.Has(role.BitViewChannel) {
			t.Fatal("view should remain")
		}
	})

	t.Run("administrator", func(t *testing.T) {
		admin := role.RoleBits{Allow: role.PermissionSet{}.With(role.BitAdministrator)}
		got := role.EvaluateBase(owner, member, []role.RoleBits{everyone, admin})
		if !got.Has(role.BitManageCommunity) || !got.Has(role.BitBanMembers) {
			t.Fatal("ADMINISTRATOR should expand to AllBits")
		}
	})
}
