package unit_test

import (
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

func TestEvaluateEffective(t *testing.T) {
	t.Parallel()
	owner := uuid.Must(uuid.NewV7())
	member := uuid.Must(uuid.NewV7())
	memID := uuid.Must(uuid.NewV7())
	cid := uuid.Must(uuid.NewV7())
	everyoneID := uuid.Must(uuid.NewV7())
	now := time.Now().UTC()

	everyone := role.EvalRole{
		ID: everyoneID, Allow: role.EveryoneDefaultAllow, IsDefault: true,
	}

	base := func() role.EffectiveInput {
		return role.EffectiveInput{
			OwnerUserID: owner, UserID: member, MembershipID: memID,
			MemberStatus: "ACTIVE", CommunityID: cid, CommunityState: "ACTIVE",
			Roles: []role.EvalRole{everyone}, Now: now,
		}
	}

	t.Run("owner_all", func(t *testing.T) {
		in := base()
		in.UserID = owner
		bits, ok := role.EvaluateEffective(in)
		if !ok || !bits.Has(role.BitAdministrator) {
			t.Fatalf("owner ok=%v bits=%v", ok, bits.BitString())
		}
	})

	t.Run("non_active_deny", func(t *testing.T) {
		in := base()
		in.MemberStatus = "PENDING"
		if _, ok := role.EvaluateEffective(in); ok {
			t.Fatal("pending should deny")
		}
	})

	t.Run("muted_strips_send", func(t *testing.T) {
		in := base()
		until := now.Add(time.Hour)
		in.MutedUntil = &until
		bits, ok := role.EvaluateEffective(in)
		if !ok {
			t.Fatal("expected ok")
		}
		if bits.Has(role.BitSendMessages) || bits.Has(role.BitAddReactions) {
			t.Fatal("mute should strip send/react")
		}
		if !bits.Has(role.BitViewChannel) {
			t.Fatal("view should remain")
		}
	})

	t.Run("private_needs_override_view", func(t *testing.T) {
		chID := uuid.Must(uuid.NewV7())
		in := base()
		in.Channel = &role.ChannelEval{
			ID: chID, CommunityID: cid, Visibility: "PRIVATE", State: "ACTIVE", ChannelType: "TEXT",
		}
		if _, ok := role.EvaluateEffective(in); ok {
			t.Fatal("private without override view should deny")
		}
		in.Overrides = []role.ChannelOverride{{
			PrincipalType: "ROLE", PrincipalID: everyoneID,
			Allow: role.PermissionSet{}.With(role.BitViewChannel),
		}}
		bits, ok := role.EvaluateEffective(in)
		if !ok || !bits.Has(role.BitViewChannel) {
			t.Fatalf("private with override view: ok=%v", ok)
		}
	})

	t.Run("admin_expands", func(t *testing.T) {
		in := base()
		in.Roles = append(in.Roles, role.EvalRole{
			ID: uuid.Must(uuid.NewV7()), Allow: role.PermissionSet{}.With(role.BitAdministrator),
		})
		bits, ok := role.EvaluateEffective(in)
		if !ok || !bits.Has(role.BitManageCommunity) {
			t.Fatal("admin should expand")
		}
	})

	t.Run("archived_strips_write", func(t *testing.T) {
		chID := uuid.Must(uuid.NewV7())
		in := base()
		in.Channel = &role.ChannelEval{
			ID: chID, CommunityID: cid, Visibility: "INHERIT", State: "ARCHIVED", ChannelType: "TEXT",
		}
		bits, ok := role.EvaluateEffective(in)
		if !ok {
			t.Fatal("archived should still allow view")
		}
		if !bits.Has(role.BitViewChannel) || !bits.Has(role.BitReadHistory) {
			t.Fatal("view/read should remain")
		}
		if bits.Has(role.BitSendMessages) || bits.Has(role.BitAddReactions) || bits.Has(role.BitManageMessages) {
			t.Fatal("archived should strip write bits")
		}
	})

	t.Run("announcement_strips_base_send", func(t *testing.T) {
		chID := uuid.Must(uuid.NewV7())
		in := base()
		in.Channel = &role.ChannelEval{
			ID: chID, CommunityID: cid, Visibility: "INHERIT", State: "ACTIVE", ChannelType: "ANNOUNCEMENT",
		}
		bits, ok := role.EvaluateEffective(in)
		if !ok {
			t.Fatal("expected ok")
		}
		if bits.Has(role.BitSendMessages) {
			t.Fatal("announcement should strip base SEND without manage/override")
		}
	})
}
