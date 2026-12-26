/**
 * Channel permission overrides (MANAGE_CHANNELS / MANAGE_ROLES): pick a role
 * or a member, then set each bit to inherit, allow or deny for this channel.
 * All bits back to inherit deletes the override row. Same routes as the web
 * channel-overrides panel; Community checks every change.
 */
import type { PermissionBit } from "@glitch/client/community/types";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { Stack, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { run } from "@/components/admin/common";
import { ErrorRetry, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { admin, adminKeys, overrideBody, overrideStates, useProfiles, type OverrideState } from "@/lib/admin";
import { PERMISSION_GROUPS } from "@/lib/permission-catalog";
import { colors, fonts, radius, space } from "@/theme";

type Principal = { type: "ROLE" | "MEMBER"; id: string };
const STATES: OverrideState[] = ["DENY", "INHERIT", "ALLOW"];

export default function ChannelOverrides() {
  const { communityId, channelId, name } = useLocalSearchParams<{ communityId: string; channelId: string; name?: string }>();
  const overrides = useQuery({ queryKey: adminKeys.overrides(channelId), queryFn: () => admin.overrides(channelId) });
  const roles = useQuery({ queryKey: adminKeys.roles(communityId), queryFn: () => admin.roles(communityId) });
  const [kind, setKind] = useState<"ROLE" | "MEMBER">("ROLE");
  const members = useInfiniteQuery({
    queryKey: adminKeys.members(communityId),
    enabled: kind === "MEMBER",
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam }) => admin.members(communityId, pageParam),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const memberIds = (members.data?.pages[0]?.items ?? []).map((m) => m.user_id);
  const overriddenMembers = (overrides.data?.items ?? []).filter((o) => o.principal_type === "MEMBER").map((o) => o.principal_id);
  const profiles = useProfiles([...overriddenMembers, ...memberIds]);
  const [picked, setPicked] = useState<Principal | null>(null);
  const [busy, setBusy] = useState(false);

  const roleList = [...(roles.data?.items ?? [])].sort((a, b) => b.priority - a.priority);
  const principal: Principal | null = picked ?? (roleList[0] ? { type: "ROLE", id: roleList.find((r) => r.is_default)?.id ?? roleList[0].id } : null);
  const row = overrides.data?.items.find((o) => principal && o.principal_type === principal.type && o.principal_id === principal.id);
  const states = overrideStates(row);
  const has = (type: "ROLE" | "MEMBER", id: string) => overrides.data?.items.some((o) => o.principal_type === type && o.principal_id === id);
  const memberName = (id: string) => profiles.data?.[id]?.displayName ?? id.slice(0, 8);

  const set = async (bit: PermissionBit, state: OverrideState) => {
    if (!principal) return;
    const next = { ...states };
    if (state === "INHERIT") delete next[bit];
    else next[bit] = state;
    const body = overrideBody(next);
    setBusy(true);
    await run(
      () =>
        body
          ? admin.putOverride(channelId, principal.type, principal.id, body)
          : admin.deleteOverride(channelId, principal.type, principal.id).catch((err: { status?: number }) => {
              // Nothing to delete yet is fine.
              if (err?.status !== 404) throw err;
            }),
      [adminKeys.overrides(channelId)],
    );
    setBusy(false);
  };

  if (overrides.isPending || roles.isPending) return <Loading />;
  if (overrides.isError || roles.isError)
    return (
      <ErrorRetry
        onRetry={() => {
          void overrides.refetch();
          void roles.refetch();
        }}
      />
    );

  return (
    <ScrollView contentContainerStyle={styles.pad}>
      <Stack.Screen options={{ title: name ? t("overrides.titleOf", { name }) : t("overrides.title") }} />
      <Muted style={styles.hint}>{t("overrides.hint")}</Muted>
      <View style={styles.row}>
        {(["ROLE", "MEMBER"] as const).map((k) => (
          <Pressable key={k} onPress={() => setKind(k)} style={[styles.chip, kind === k && styles.chipOn]} accessibilityRole="tab" accessibilityState={{ selected: kind === k }}>
            <Text style={[styles.chipText, kind === k && styles.chipTextOn]}>{t(k === "ROLE" ? "overrides.roles" : "overrides.members")}</Text>
          </Pressable>
        ))}
      </View>
      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.row}>
        {kind === "ROLE"
          ? roleList.map((r) => {
              const on = principal?.type === "ROLE" && principal.id === r.id;
              return (
                <Pressable key={r.id} onPress={() => setPicked({ type: "ROLE", id: r.id })} style={[styles.chip, on && styles.chipOn]}>
                  <Text style={[styles.chipText, on && styles.chipTextOn]}>
                    {has("ROLE", r.id) ? "● " : ""}
                    {r.name}
                  </Text>
                </Pressable>
              );
            })
          : [...new Set([...overriddenMembers, ...memberIds])].map((id) => {
              const on = principal?.type === "MEMBER" && principal.id === id;
              return (
                <Pressable key={id} onPress={() => setPicked({ type: "MEMBER", id })} style={[styles.chip, on && styles.chipOn]}>
                  <Text style={[styles.chipText, on && styles.chipTextOn]}>
                    {has("MEMBER", id) ? "● " : ""}
                    {memberName(id)}
                  </Text>
                </Pressable>
              );
            })}
      </ScrollView>
      {kind === "MEMBER" && members.isPending ? <Loading /> : null}

      {principal ? (
        PERMISSION_GROUPS.map((g) => (
          <View key={g.id} style={styles.group}>
            <Text style={styles.groupTitle}>{t(`permissions.groups.${g.id}`).toUpperCase()}</Text>
            {g.bits.map((bit) => {
              const cur = states[bit] ?? "INHERIT";
              return (
                <View key={bit} style={styles.bit}>
                  <Text style={styles.bitLabel} numberOfLines={2}>
                    {t(`permissions.bits.${bit}.label`)}
                  </Text>
                  <View style={styles.segment} accessibilityRole="radiogroup" accessibilityLabel={t(`permissions.bits.${bit}.label`)}>
                    {STATES.map((s) => {
                      const on = cur === s;
                      return (
                        <Pressable
                          key={s}
                          onPress={() => !on && void set(bit, s)}
                          disabled={busy}
                          style={[styles.seg, on && (s === "ALLOW" ? styles.segAllow : s === "DENY" ? styles.segDeny : styles.segInherit)]}
                          accessibilityRole="radio"
                          accessibilityState={{ checked: on }}
                          accessibilityLabel={t(`overrides.states.${s}`)}
                        >
                          <Text style={[styles.segText, on && styles.segTextOn]}>{s === "ALLOW" ? "✓" : s === "DENY" ? "✕" : "/"}</Text>
                        </Pressable>
                      );
                    })}
                  </View>
                </View>
              );
            })}
          </View>
        ))
      ) : (
        <Muted>{t("overrides.pick")}</Muted>
      )}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  pad: { padding: space.lg, gap: space.sm },
  hint: { fontSize: 12 },
  row: { flexDirection: "row", gap: space.sm, flexWrap: "nowrap" },
  chip: { paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, borderWidth: 1, borderColor: colors.border },
  chipOn: { backgroundColor: colors.text, borderColor: colors.text },
  chipText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
  chipTextOn: { color: colors.bg },
  group: { marginTop: space.md, gap: 2 },
  groupTitle: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 12, letterSpacing: 0.5, marginBottom: space.xs },
  bit: { flexDirection: "row", alignItems: "center", gap: space.md, paddingVertical: 6 },
  bitLabel: { flex: 1, color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  segment: { flexDirection: "row", borderRadius: radius.pill, backgroundColor: colors.surface, padding: 2 },
  seg: { width: 38, height: 30, borderRadius: radius.pill, alignItems: "center", justifyContent: "center" },
  segAllow: { backgroundColor: "#16a34a" },
  segDeny: { backgroundColor: "#dc2626" },
  segInherit: { backgroundColor: colors.surface2 },
  segText: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 14 },
  segTextOn: { color: "#fff" },
});
