/**
 * Admin → Invites: list, create (expiry choice), share or copy the link once
 * (Community returns the full code only on create), revoke (MANAGE_INVITES).
 */
import type { InviteDto } from "@glitch/client/api/community-types";
import type { PermissionBit } from "@glitch/client/community/types";
import { useQuery } from "@tanstack/react-query";
import * as Clipboard from "expo-clipboard";
import { Alert, FlatList, Share } from "react-native";
import { showActionSheet } from "@/components/action-sheet";
import { Empty, ErrorRetry, Loading } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { admin, adminErrorKey, adminKeys } from "@/lib/admin";
import { ApiError, BFF_URL } from "@/lib/api";
import { queryClient } from "@/lib/query";
import { confirm, Row, run } from "./common";

const EXPIRY: { key: string; seconds: number | null }[] = [
  { key: "day", seconds: 86_400 },
  { key: "week", seconds: 7 * 86_400 },
  { key: "never", seconds: null },
];

export function InvitesTab({ communityId, can }: { communityId: string; can: (b: PermissionBit) => boolean }) {
  const q = useQuery({ queryKey: adminKeys.invites(communityId), queryFn: () => admin.invites(communityId) });
  const keys = [adminKeys.invites(communityId)];

  const share = (code: string) => {
    const url = `${BFF_URL}/invite/${encodeURIComponent(code)}`;
    Alert.alert(t("admin.invites.created"), url, [
      { text: t("admin.invites.copy"), onPress: () => void Clipboard.setStringAsync(url) },
      { text: t("admin.invites.share"), onPress: () => void Share.share({ message: url }) },
    ]);
  };

  const create = () =>
    showActionSheet({
      title: t("admin.invites.expires"),
      actions: EXPIRY.map((e) => ({
        label: t(`admin.invites.expiry.${e.key}`),
        icon: "time-outline",
        onPress: () =>
          void admin
            .createInvite(communityId, { expires_in: e.seconds })
            .then((inv) => {
              void queryClient.invalidateQueries({ queryKey: keys[0] });
              if (inv.code) share(inv.code);
            })
            .catch((err) => Alert.alert(t(adminErrorKey(err instanceof ApiError ? err.code : undefined)))),
      })),
    });

  const open = (inv: InviteDto) => {
    if (!can("MANAGE_INVITES") || inv.state !== "ACTIVE") return;
    confirm(t("admin.invites.revokeConfirm", { code: inv.code_prefix }), t("admin.invites.revoke"), () => void run(() => admin.revokeInvite(communityId, inv), keys));
  };

  if (q.isPending) return <Loading />;
  if (q.isError) return <ErrorRetry onRetry={() => void q.refetch()} />;
  return (
    <FlatList
      data={q.data.items}
      keyExtractor={(i) => i.id}
      ListHeaderComponent={<Row title={t("admin.invites.new")} icon="add-circle-outline" onPress={create} />}
      ListEmptyComponent={<Empty title={t("admin.invites.empty")} hint={t("admin.invites.emptyHint")} />}
      renderItem={({ item }) => (
        <Row
          title={`${item.code_prefix}…`}
          icon={item.state === "ACTIVE" ? "link-outline" : "close-circle-outline"}
          subtitle={[
            t("admin.invites.uses", { used: item.used_count, max: item.max_uses ?? "∞" }),
            item.expires_at ? t("admin.invites.until", { date: shortTime(item.expires_at) }) : t("admin.invites.noExpiry"),
            item.state !== "ACTIVE" ? t("admin.invites.inactive") : "",
          ]
            .filter(Boolean)
            .join(" · ")}
          onPress={() => open(item)}
        />
      )}
    />
  );
}
