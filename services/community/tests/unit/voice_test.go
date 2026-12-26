package unit_test

import (
	"testing"
	"time"

	"github.com/devcldkai229/glitch/services/community/internal/domain/channel"
	"github.com/devcldkai229/glitch/services/community/internal/domain/role"
	"github.com/google/uuid"
)

// GL-ADR-032: voice bits exist only on VOICE channels; @everyone may connect
// and speak by default; archive and timeout take voice away; owners keep all.
func TestVoicePermissions(t *testing.T) {
	t.Parallel()
	owner, member := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	memID, cid := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	everyone := role.EvalRole{ID: uuid.Must(uuid.NewV7()), Allow: role.EveryoneDefaultAllow, IsDefault: true}
	now := time.Now().UTC()
	in := func(chType, state string) role.EffectiveInput {
		return role.EffectiveInput{
			OwnerUserID: owner, UserID: member, MembershipID: memID, MemberStatus: "ACTIVE",
			CommunityID: cid, CommunityState: "ACTIVE", Roles: []role.EvalRole{everyone}, Now: now,
			Channel: &role.ChannelEval{ID: uuid.Must(uuid.NewV7()), CommunityID: cid, Visibility: "INHERIT", State: state, ChannelType: chType},
		}
	}

	bits, ok := role.EvaluateEffective(in("VOICE", "ACTIVE"))
	if !ok || !bits.Has(role.BitConnectVoice) || !bits.Has(role.BitSpeak) || !bits.Has(role.BitSendMessages) {
		t.Fatalf("member on VOICE: connect+speak+chat expected, got %s", bits.HexString())
	}
	if bits.Has(role.BitMuteMembers) || bits.Has(role.BitMoveMembers) {
		t.Fatal("moderation bits are not default")
	}
	if !bits.Has(role.BitStream) || !bits.Has(role.BitShareScreen) {
		t.Fatal("camera and screen share are on for @everyone by default (owner decision)")
	}
	if bits, _ := role.EvaluateEffective(in("TEXT", "ACTIVE")); !bits.Disjoint(role.VoiceBits) {
		t.Fatal("voice bits must be stripped outside VOICE channels")
	}
	o := in("TEXT", "ACTIVE")
	o.UserID = owner
	if bits, _ := role.EvaluateEffective(o); !bits.Disjoint(role.VoiceBits) {
		t.Fatal("even the owner has no voice bits on a TEXT channel")
	}
	o = in("VOICE", "ACTIVE")
	o.UserID = owner
	if bits, _ := role.EvaluateEffective(o); !bits.Covers(role.VoiceBits) {
		t.Fatal("owner has every voice bit on VOICE")
	}
	if bits, _ := role.EvaluateEffective(in("VOICE", "ARCHIVED")); bits.Has(role.BitConnectVoice) || bits.Has(role.BitSpeak) || bits.Has(role.BitShareScreen) {
		t.Fatal("archived VOICE channel is read-only")
	}
	timedOut := in("VOICE", "ACTIVE")
	until := now.Add(time.Hour)
	timedOut.MutedUntil = &until
	if bits, _ := role.EvaluateEffective(timedOut); bits.Has(role.BitConnectVoice) || bits.Has(role.BitSpeak) || bits.Has(role.BitStream) || bits.Has(role.BitShareScreen) {
		t.Fatal("a timed-out member cannot join or talk")
	}

	names, okNames := role.ParsePermissionNames([]string{"CONNECT_VOICE", "SPEAK", "MUTE_MEMBERS", "DEAFEN_MEMBERS", "MOVE_MEMBERS", "STREAM", "SHARE_SCREEN"})
	if !okNames || !names.Covers(role.VoiceBits) || !role.VoiceBits.Covers(names) {
		t.Fatalf("permission names: %v", names)
	}
	if !channel.ChannelTypeVoice.Valid() || channel.DefaultVoiceUserLimit != 25 {
		t.Fatal("VOICE channel type")
	}
}
