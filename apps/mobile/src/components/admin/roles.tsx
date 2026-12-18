/**
 * Admin → Roles (MANAGE_ROLES): roles by priority, new role, open the
 * editor; long press to move up or down or delete. The default (@everyone)
 * and managed roles cannot be edited here, as on the web. Community checks
 * the hierarchy again.
 */
import type { RoleDto } from "@glitch/client/api/community-types";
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

const editable = (r: RoleDto) => !r.is_default && !r.is_managed;

export function RolesTab({ communityId }: { communityId: string }) {
  const q = useQuery({ queryKey: adminKeys.roles(communityId), queryFn: () => admin.roles(communityId) });
  const keys = [adminKeys.roles(communityId)];
  const roles = [...(q.data?.items ?? [])].sort((a, b) => b.priority - a.priority);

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

  // Swap priorities with the neighbour (both versions sent, Community rejects a stale one).
  const move = (i: number, dir: -1 | 1) => {
    const a = roles[i];
    const b = roles[i + dir];
    if (!a || !b || !editable(b)) return;
    void run(
      () =>
        admin.reorderRoles(communityId, [
          { role_id: a.id, priority: b.priority, version: a.version },
          { role_id: b.id, priority: a.priority, version: b.version },
        ]),
      keys,
    );
  };

  const more = (r: RoleDto, i: number) => {
    const actions: SheetAction[] = [{ label: t("roles.edit"), icon: "create-outline", onPress: () => openEditor(r.id) }];
    if (i > 0 && editable(roles[i - 1]!)) actions.push({ label: t("roles.moveUp"), icon: "arrow-up", onPress: () => move(i, -1) });
    if (i < roles.length - 1 && editable(roles[i + 1]!)) actions.push({ label: t("roles.moveDown"), icon: "arrow-down", onPress: () => move(i, 1) });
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
          onPress={editable(item) ? () => openEditor(item.id) : undefined}
          onLongPress={editable(item) ? () => more(item, index) : undefined}
        />
      )}
    />
  );
}

const styles = StyleSheet.create({
  dot: { width: 14, height: 14, borderRadius: 7 },
});
