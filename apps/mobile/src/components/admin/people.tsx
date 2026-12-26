/**
 * Admin → Members (roles, kick, ban), Join requests (approve, reject) and
 * Bans (unban). Names come from the BFF profile lookup. Community decides
 * every action again (hierarchy, owner protection); the bits only hide
 * controls the caller cannot use.
 */
import type { MemberListItemDto, RoleDto } from "@glitch/client/api/community-types";
import type { PermissionBit } from "@glitch/client/community/types";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { FlatList, View } from "react-native";
import { showActionSheet, type SheetAction } from "@/components/action-sheet";
import { showPrompt } from "@/components/prompt";
import { Empty, ErrorRetry, Loading } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { admin, adminKeys, useProfiles, type AdminProfile } from "@/lib/admin";
import { qk } from "@/lib/query";
import { currentSession } from "@/lib/session";
import { space } from "@/theme";
import { confirm, Row, run, SmallButton } from "./common";

const nameOf = (p: Record<string, AdminProfile> | undefined, id: string) => p?.[id]?.displayName ?? id.slice(0, 8);
const seedOf = (p: Record<string, AdminProfile> | undefined, id: string) => p?.[id]?.avatarSeed ?? null;

export function MembersTab({ communityId, can }: { communityId: string; can: (b: PermissionBit) => boolean }) {
  const members = useInfiniteQuery({
    queryKey: adminKeys.members(communityId),
    initialPageParam: undefined as string | undefined,
    queryFn: ({ pageParam }) => admin.members(communityId, pageParam),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const roles = useQuery({ queryKey: adminKeys.roles(communityId), queryFn: () => admin.roles(communityId), enabled: can("MANAGE_ROLES") });
  const items = members.data?.pages.flatMap((p) => p.items) ?? [];
  const lastPage = members.data?.pages.at(-1)?.items ?? [];
  // Names for the newest page plus the first one (lookup takes 50 ids).
  const first = useProfiles((members.data?.pages[0]?.items ?? []).map((m) => m.user_id));
  const latest = useProfiles(lastPage.map((m) => m.user_id));
  const profiles = { ...first.data, ...latest.data };
  const me = currentSession()?.user.id;
  const roleById = new Map((roles.data?.items ?? []).map((r) => [r.id, r]));
  const keys = [adminKeys.members(communityId), qk.workspace(communityId)];

  const toggleRoles = (m: MemberListItemDto, name: string) => {
    const assignable = (roles.data?.items ?? []).filter((r) => !r.is_default && !r.is_managed).sort((a, b) => b.priority - a.priority);
    if (!assignable.length) return;
    showActionSheet({
      title: t("admin.members.rolesOf", { name }),
      actions: assignable.map((r: RoleDto) => {
        const has = m.role_ids.includes(r.id);
        return {
          label: `${has ? "✓ " : ""}${r.name}`,
          icon: has ? "checkbox-outline" : "square-outline",
          onPress: () => void run(() => (has ? admin.revokeRole(communityId, m.user_id, r.id) : admin.grantRole(communityId, m.user_id, r.id)), keys),
        };
      }),
    });
  };

  const open = (m: MemberListItemDto) => {
    const name = nameOf(profiles, m.user_id);
    const actions: SheetAction[] = [];
    if (can("MANAGE_ROLES")) actions.push({ label: t("admin.members.roles"), icon: "ribbon-outline", onPress: () => toggleRoles(m, name) });
    if (can("KICK_MEMBERS"))
      actions.push({
        label: t("admin.members.kick"),
        icon: "exit-outline",
        destructive: true,
        onPress: () => confirm(t("admin.members.kickConfirm", { name }), t("admin.members.kick"), () => void run(() => admin.kick(communityId, m.user_id), keys)),
      });
    if (can("BAN_MEMBERS"))
      actions.push({
        label: t("admin.members.ban"),
        icon: "ban-outline",
        destructive: true,
        onPress: () =>
          showPrompt({
            title: t("admin.members.banConfirm", { name }),
            placeholder: t("admin.members.banReason"),
            allowEmpty: true,
            destructive: true,
            maxLength: 512,
            confirm: t("admin.members.ban"),
            onSubmit: (reason) => void run(() => admin.ban(communityId, m.user_id, reason), [...keys, adminKeys.bans(communityId)]),
          }),
      });
    if (actions.length) showActionSheet({ title: name, actions });
  };

  if (members.isPending) return <Loading />;
  if (members.isError) return <ErrorRetry onRetry={() => void members.refetch()} />;
  return (
    <FlatList
      data={items}
      keyExtractor={(m) => m.user_id}
      onEndReached={() => members.hasNextPage && !members.isFetchingNextPage && void members.fetchNextPage()}
      onEndReachedThreshold={0.5}
      ListEmptyComponent={<Empty title={t("admin.members.empty")} />}
      renderItem={({ item }) => {
        const roleNames = item.role_ids.map((id) => roleById.get(id)?.name).filter(Boolean).join(", ");
        const isMe = item.user_id === me;
        return (
          <Row
            title={item.nickname || nameOf(profiles, item.user_id)}
            subtitle={roleNames || t("admin.members.joined", { date: shortTime(item.joined_at) })}
            avatar={{ name: nameOf(profiles, item.user_id), seed: seedOf(profiles, item.user_id) }}
            onPress={isMe ? undefined : () => open(item)}
          />
        );
      }}
    />
  );
}

export function RequestsTab({ communityId }: { communityId: string }) {
  const q = useQuery({ queryKey: adminKeys.requests(communityId), queryFn: () => admin.requests(communityId) });
  const profiles = useProfiles((q.data?.items ?? []).map((r) => r.user_id));
  const keys = [adminKeys.requests(communityId), adminKeys.members(communityId)];
  if (q.isPending) return <Loading />;
  if (q.isError) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <FlatList
      data={q.data.items}
      keyExtractor={(r) => r.user_id}
      ListEmptyComponent={<Empty title={t("admin.requests.empty")} />}
      renderItem={({ item }) => (
        <Row
          title={nameOf(profiles.data, item.user_id)}
          subtitle={shortTime(item.created_at)}
          avatar={{ name: nameOf(profiles.data, item.user_id), seed: seedOf(profiles.data, item.user_id) }}
          right={
            <View style={{ flexDirection: "row", gap: space.sm }}>
              <SmallButton label={t("admin.requests.reject")} tone="danger" onPress={() => void run(() => admin.reject(communityId, item.user_id), keys)} />
              <SmallButton label={t("admin.requests.approve")} tone="accent" onPress={() => void run(() => admin.approve(communityId, item.user_id), keys)} />
            </View>
          }
        />
      )}
    />
  );
}

export function BansTab({ communityId }: { communityId: string }) {
  const q = useQuery({ queryKey: adminKeys.bans(communityId), queryFn: () => admin.bans(communityId) });
  const active = (q.data?.items ?? []).filter((b) => b.status === "ACTIVE");
  const profiles = useProfiles(active.map((b) => b.user_id));
  if (q.isPending) return <Loading />;
  if (q.isError) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <FlatList
      data={active}
      keyExtractor={(b) => b.id}
      ListEmptyComponent={<Empty title={t("admin.bans.empty")} />}
      renderItem={({ item }) => {
        const name = nameOf(profiles.data, item.user_id);
        return (
          <Row
            title={name}
            subtitle={item.reason || (item.ends_at ? t("admin.bans.until", { date: shortTime(item.ends_at) }) : t("admin.bans.permanent"))}
            avatar={{ name, seed: seedOf(profiles.data, item.user_id) }}
            right={
              <SmallButton
                label={t("admin.bans.unban")}
                onPress={() =>
                  confirm(t("admin.bans.unbanConfirm", { name }), t("admin.bans.unban"), () => void run(() => admin.unban(communityId, item.user_id), [adminKeys.bans(communityId)]))
                }
              />
            }
          />
        );
      }}
    />
  );
}
