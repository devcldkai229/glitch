/**
 * Community admin: one tab row, each tab shown only when the caller's
 * community-wide bits allow it. Community checks every call again.
 */
import type { PermissionBit } from "@glitch/client/community/types";
import { Stack, useLocalSearchParams } from "expo-router";
import { useState } from "react";
import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import { ChannelsTab } from "@/components/admin/channels";
import { GeneralTab } from "@/components/admin/general";
import { InvitesTab } from "@/components/admin/invites";
import { BansTab, MembersTab, RequestsTab } from "@/components/admin/people";
import { RolesTab } from "@/components/admin/roles";
import { Empty, ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { usePermissions } from "@/lib/admin";
import { colors, fonts, radius, space } from "@/theme";

type TabKey = "general" | "channels" | "roles" | "members" | "requests" | "invites" | "bans";
const TABS: { key: TabKey; bits: PermissionBit[] }[] = [
  { key: "general", bits: ["MANAGE_COMMUNITY"] },
  { key: "channels", bits: ["MANAGE_CHANNELS"] },
  { key: "roles", bits: ["MANAGE_ROLES"] },
  { key: "members", bits: ["MANAGE_ROLES", "MANAGE_MEMBERS", "KICK_MEMBERS", "BAN_MEMBERS"] },
  { key: "requests", bits: ["MANAGE_MEMBERS"] },
  { key: "invites", bits: ["CREATE_INVITE", "MANAGE_INVITES"] },
  { key: "bans", bits: ["BAN_MEMBERS"] },
];

export default function CommunityAdmin() {
  const { id, name } = useLocalSearchParams<{ id: string; name?: string }>();
  const perms = usePermissions(id);
  const visible = TABS.filter((tab) => tab.bits.some((b) => perms.can(b)));
  const [picked, setPicked] = useState<TabKey | null>(null);
  const tab = visible.find((v) => v.key === picked)?.key ?? visible[0]?.key;

  const title = <Stack.Screen options={{ title: name ? t("admin.titleOf", { name }) : t("admin.title") }} />;
  if (perms.isPending) return (<>{title}<Loading /></>);
  if (perms.isError) return (<>{title}<ErrorRetry onRetry={() => void perms.refetch()} /></>);
  if (!tab) return (<>{title}<Empty title={t("admin.noAccess")} /></>);

  return (
    <View style={styles.flex}>
      {title}
      <View>
        <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.tabs} accessibilityRole="tablist">
          {visible.map((v) => {
            const on = v.key === tab;
            return (
              <Pressable
                key={v.key}
                onPress={() => setPicked(v.key)}
                style={[styles.tab, on && styles.tabOn]}
                accessibilityRole="tab"
                accessibilityState={{ selected: on }}
              >
                <Text style={[styles.tabText, on && styles.tabTextOn]}>{t(`admin.tabs.${v.key}`)}</Text>
              </Pressable>
            );
          })}
        </ScrollView>
      </View>
      <View style={styles.flex}>
        {tab === "general" ? <GeneralTab communityId={id} /> : null}
        {tab === "channels" ? <ChannelsTab communityId={id} /> : null}
        {tab === "roles" ? <RolesTab communityId={id} /> : null}
        {tab === "members" ? <MembersTab communityId={id} can={perms.can} /> : null}
        {tab === "requests" ? <RequestsTab communityId={id} /> : null}
        {tab === "invites" ? <InvitesTab communityId={id} can={perms.can} /> : null}
        {tab === "bans" ? <BansTab communityId={id} /> : null}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  tabs: { paddingHorizontal: space.lg, paddingVertical: space.sm, gap: space.sm },
  tab: { paddingHorizontal: space.md, paddingVertical: 7, borderRadius: radius.pill, backgroundColor: colors.surface },
  tabOn: { backgroundColor: colors.accent },
  tabText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  tabTextOn: { color: colors.bg },
});
