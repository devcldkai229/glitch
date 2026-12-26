/**
 * Edit one role: name, colour and its allowed permissions, grouped as on the
 * web. A switch is off-limits when the caller does not hold that bit
 * (ADMINISTRATOR holds all). Each change is saved at once with the role's
 * version; Community checks the hierarchy and the bits again. For @everyone
 * only the permissions change, and a management permission asks first.
 */
import type { PermissionBit } from "@glitch/client/community/types";
import { POWERFUL_BITS } from "@glitch/client/community/role-order";
import { useQuery } from "@tanstack/react-query";
import { Stack, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Switch, Text, TextInput, View } from "react-native";
import { ROLE_COLORS } from "@/components/admin/roles";
import { confirm, run } from "@/components/admin/common";
import { ErrorRetry, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { admin, adminKeys, bitString, roleBits, usePermissions } from "@/lib/admin";
import { PERMISSION_GROUPS } from "@/lib/permission-catalog";
import { colors, fonts, radius, space } from "@/theme";

export default function RoleEditor() {
  const { communityId, roleId } = useLocalSearchParams<{ communityId: string; roleId: string }>();
  const q = useQuery({ queryKey: adminKeys.roles(communityId), queryFn: () => admin.roles(communityId) });
  const perms = usePermissions(communityId);
  const [name, setName] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const role = q.data?.items.find((r) => r.id === roleId);
  const keys = [adminKeys.roles(communityId), adminKeys.perms(communityId)];

  if (q.isPending) return <Loading />;
  if (q.isError) return <ErrorRetry onRetry={() => void q.refetch()} />;
  if (!role) return <Muted style={styles.pad}>{t("roles.gone")}</Muted>;

  const allow = roleBits(role.allow_bits);
  const patch = async (body: { name?: string; color_hex?: string; allow_bits?: string }) => {
    setBusy(true);
    await run(() => admin.patchRole(communityId, role.id, { version: role.version, ...body }), keys);
    setBusy(false);
  };
  const toggle = (bit: PermissionBit, on: boolean) => {
    const next = new Set(allow);
    if (on) next.add(bit);
    else next.delete(bit);
    const apply = () => void patch({ allow_bits: bitString(next) });
    if (on && role.is_default && POWERFUL_BITS.has(bit)) {
      confirm(t("roles.everyoneConfirm", { permission: t(`permissions.bits.${bit}.label`) }), t("overrides.states.ALLOW"), apply, t("roles.everyoneWarning"));
    } else apply();
  };
  const saveName = () => {
    const n = (name ?? role.name).trim();
    setName(null);
    if (n && n !== role.name) void patch({ name: n });
  };

  return (
    <ScrollView contentContainerStyle={styles.pad} keyboardShouldPersistTaps="handled">
      <Stack.Screen options={{ title: role.name }} />
      {role.is_default ? <Muted>{t("roles.everyoneHint")}</Muted> : (<>
      <Text style={styles.label}>{t("roles.name")}</Text>
      <TextInput
        style={styles.input}
        value={name ?? role.name}
        onChangeText={setName}
        onBlur={saveName}
        onSubmitEditing={saveName}
        maxLength={100}
        editable={!busy}
        accessibilityLabel={t("roles.name")}
      />
      <Text style={styles.label}>{t("roles.color")}</Text>
      <View style={styles.colors}>
        {ROLE_COLORS.map((c) => {
          const on = (role.color_hex ?? "").toLowerCase() === c;
          return (
            <Pressable
              key={c}
              onPress={() => !on && void patch({ color_hex: c })}
              disabled={busy}
              style={[styles.swatch, { backgroundColor: c }, on && styles.swatchOn]}
              accessibilityRole="radio"
              accessibilityState={{ checked: on }}
              accessibilityLabel={c}
            />
          );
        })}
      </View>
      </>)}
      <Muted style={styles.hint}>{t("roles.grantHint")}</Muted>
      {PERMISSION_GROUPS.map((g) => (
        <View key={g.id} style={styles.group}>
          <Text style={styles.groupTitle}>{t(`permissions.groups.${g.id}`).toUpperCase()}</Text>
          {g.bits.map((bit) => {
            const grantable = perms.can(bit);
            return (
              <View key={bit} style={styles.bit}>
                <View style={styles.flex}>
                  <Text style={[styles.bitLabel, !grantable && styles.dim]}>{t(`permissions.bits.${bit}.label`)}</Text>
                  <Text style={styles.bitDesc}>{t(`permissions.bits.${bit}.description`)}</Text>
                </View>
                <Switch
                  value={allow.has(bit)}
                  onValueChange={(v) => toggle(bit, v)}
                  disabled={busy || !grantable}
                  trackColor={{ true: colors.accent, false: colors.border }}
                  accessibilityLabel={t(`permissions.bits.${bit}.label`)}
                />
              </View>
            );
          })}
        </View>
      ))}
    </ScrollView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  pad: { padding: space.lg, gap: space.sm },
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: space.sm },
  input: { minHeight: 46, borderRadius: radius.md, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.surface, color: colors.text, fontFamily: fonts.body, fontSize: 16, paddingHorizontal: space.md },
  colors: { flexDirection: "row", flexWrap: "wrap", gap: space.sm },
  swatch: { width: 32, height: 32, borderRadius: 16 },
  swatchOn: { borderWidth: 3, borderColor: colors.text },
  hint: { fontSize: 12, marginTop: space.sm },
  group: { marginTop: space.md, gap: 2 },
  groupTitle: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 12, letterSpacing: 0.5, marginBottom: space.xs },
  bit: { flexDirection: "row", alignItems: "center", gap: space.md, paddingVertical: space.sm },
  bitLabel: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 15 },
  bitDesc: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginTop: 1 },
  dim: { color: colors.muted },
});
