/**
 * Admin → Roles (MANAGE_ROLES): roles by priority, new role, open the
 * editor; long press to move up or down or delete. @everyone opens the
 * editor for its permissions only (it cannot move or be deleted); managed
 * roles are read-only. Community checks the hierarchy again.
 */
import type { RoleDto } from "@glitch/client/api/community-types";
import { moveRole, sortRoles } from "@glitch/client/community/role-order";
import { useQuery } from "@tanstack/react-query";
import { router } from "expo-router";
import { FlatList, StyleSheet, View } from "react-native";
import { showActionSheet, type SheetAction } from "@/components/action-sheet";
import { showPrompt } from "@/components/prompt";
import { ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { admin, adminKeys, bitString } from "@/lib/admin";
import { confirm, Row, run } from "./common";

export const ROLE_COLORS = ["#38bdf8", "#a78bfa", "#f472b6", "#fb7185", "#fb923c", "#facc15", "#4ade80", "#2dd4bf", "#94a3b8"];

const custom = (r: RoleDto) => !r.is_default && !r.is_managed;

export function RolesTab({ communityId }: { communityId: string }) {
  const q = useQuery({ queryKey: adminKeys.roles(communityId), queryFn: () => admin.roles(communityId) });
  const keys = [adminKeys.roles(communityId)];
  const roles = sortRoles((q.data?.items ?? []).map((r) => ({ ...r, isDefault: r.is_default })));

  const openEditor = (roleId: string) => router.push({ pathname: "/community/admin/role", params: { communityId, roleId } });

  const create = () =>
    showPrompt({
      title: t("roles.new"),
      placeholder: t("roles.name"),
      confirm: t("admin.create"),
      maxLength: 100,
      onSubmit: (name) =>
        void run(async () => {
          const r = await admin.createRole(communityId, { name, color_hex: ROLE_COLORS[0], allow_bits: bitString([]), deny_bits: bitString([]) });
          openEditor(r.id);
        }, keys),
    });

  const move = (r: RoleDto, dir: "up" | "down") => {
    const body = moveRole(roles, r.id, dir);
    if (body?.length) void run(() => admin.reorderRoles(communityId, body), keys);
  };

  const more = (r: RoleDto, i: number) => {
    const actions: SheetAction[] = [{ label: t("roles.edit"), icon: "create-outline", onPress: () => openEditor(r.id) }];
    if (i > 0) actions.push({ label: t("roles.moveUp"), icon: "arrow-up", onPress: () => move(r, "up") });
    if (roles[i + 1] && !roles[i + 1]!.is_default) actions.push({ label: t("roles.moveDown"), icon: "arrow-down", onPress: () => move(r, "down") });
    actions.push({
      label: t("roles.delete"),
      icon: "trash-outline",
      destructive: true,
      onPress: () => confirm(t("roles.deleteConfirm", { name: r.name }), t("roles.delete"), () => void run(() => admin.deleteRole(communityId, r), keys)),
    });
    showActionSheet({ title: r.name, actions });
  };

  if (q.isPending) return <Loading />;
  if (q.isError) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <FlatList
      data={roles}
      keyExtractor={(r) => r.id}
      ListHeaderComponent={<Row title={t("roles.new")} icon="add-circle-outline" onPress={create} />}
      renderItem={({ item, index }) => (
        <Row
          title={item.name}
          subtitle={item.is_default ? t("roles.defaultHint") : item.is_managed ? t("roles.managedHint") : undefined}
          right={<View style={[styles.dot, { backgroundColor: item.color_hex || "#94a3b8" }]} />}
          onPress={!item.is_managed ? () => openEditor(item.id) : undefined}
          onLongPress={custom(item) ? () => more(item, index) : undefined}
        />
      )}
    />
  );
}

const styles = StyleSheet.create({
  dot: { width: 14, height: 14, borderRadius: 7 },
});
