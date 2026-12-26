/**
 * Admin → Channels (MANAGE_CHANNELS): new category, new channel (in a
 * category or loose), rename, topic, archive. Edits read the channel first so
 * the If-Match version is current.
 */
import { Ionicons } from "@expo/vector-icons";
import type { ChannelNode, ChannelType } from "@glitch/client/community/types";
import { useQuery } from "@tanstack/react-query";
import { router } from "expo-router";
import { useMemo } from "react";
import { FlatList } from "react-native";
import { showActionSheet } from "@/components/action-sheet";
import { showPrompt } from "@/components/prompt";
import { ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { admin } from "@/lib/admin";
import { getWorkspace } from "@/lib/bff";
import { qk } from "@/lib/query";
import { confirm, Row, run, SectionHeader } from "./common";

type Item = { kind: "category"; id: string | null; name: string } | { kind: "channel"; ch: ChannelNode };

const ICON: Record<string, keyof typeof Ionicons.glyphMap> = {
  TEXT: "chatbubble-outline",
  ANNOUNCEMENT: "megaphone-outline",
  VOICE: "volume-medium-outline",
  LIVE: "radio-outline",
};
const TYPES: ChannelType[] = ["TEXT", "VOICE", "ANNOUNCEMENT"];

export function ChannelsTab({ communityId }: { communityId: string }) {
  const ws = useQuery({ queryKey: qk.workspace(communityId), queryFn: () => getWorkspace(communityId) });
  const keys = [qk.workspace(communityId)];

  const items = useMemo<Item[]>(() => {
    const d = ws.data;
    if (!d) return [];
    const active = d.channels.filter((c) => c.state === "ACTIVE").sort((a, b) => a.position - b.position);
    const out: Item[] = [{ kind: "category", id: null, name: t("communities.uncategorized") }];
    active.filter((c) => !c.categoryId).forEach((ch) => out.push({ kind: "channel", ch }));
    for (const cat of d.categories.filter((c) => !c.archived).sort((a, b) => a.position - b.position)) {
      out.push({ kind: "category", id: cat.id, name: cat.name });
      active.filter((c) => c.categoryId === cat.id).forEach((ch) => out.push({ kind: "channel", ch }));
    }
    return out;
  }, [ws.data]);

  const newCategory = () =>
    showPrompt({
      title: t("admin.channels.newCategory"),
      placeholder: t("admin.channels.categoryName"),
      confirm: t("admin.create"),
      onSubmit: (name) => void run(() => admin.createCategory(communityId, name), keys),
    });

  const newChannel = (categoryId: string | null) =>
    showActionSheet({
      title: t("admin.channels.pickType"),
      actions: TYPES.map((type) => ({
        label: t(`admin.channels.types.${type}`),
        icon: ICON[type],
        onPress: () =>
          showPrompt({
            title: t("admin.channels.newChannel"),
            placeholder: t("admin.channels.channelName"),
            confirm: t("admin.create"),
            onSubmit: (name) => void run(() => admin.createChannel(communityId, { name, channel_type: type, category_id: categoryId }), keys),
          }),
      })),
    });

  const edit = (ch: ChannelNode) =>
    showActionSheet({
      title: ch.name,
      actions: [
        {
          label: t("admin.channels.rename"),
          icon: "create-outline",
          onPress: () =>
            showPrompt({
              title: t("admin.channels.rename"),
              initial: ch.name,
              onSubmit: (name) =>
                void run(async () => {
                  const cur = await admin.channel(ch.id);
                  return admin.patchChannel(ch.id, cur.version, { name });
                }, keys),
            }),
        },
        {
          label: t("admin.channels.topic"),
          icon: "information-circle-outline",
          onPress: () =>
            showPrompt({
              title: t("admin.channels.topic"),
              initial: ch.topic,
              allowEmpty: true,
              maxLength: 1024,
              onSubmit: (topic) =>
                void run(async () => {
                  const cur = await admin.channel(ch.id);
                  return admin.patchChannel(ch.id, cur.version, { topic: topic || null });
                }, keys),
            }),
        },
        {
          label: t("overrides.title"),
          icon: "lock-closed-outline",
          onPress: () => router.push({ pathname: "/community/admin/overrides", params: { communityId, channelId: ch.id, name: ch.name } }),
        },
        {
          label: t("admin.channels.archive"),
          icon: "archive-outline",
          destructive: true,
          onPress: () =>
            confirm(
              t("admin.channels.archiveConfirm", { name: ch.name }),
              t("admin.channels.archive"),
              () =>
                void run(async () => {
                  const cur = await admin.channel(ch.id);
                  return admin.archiveChannel(ch.id, cur.version);
                }, keys),
              t("admin.channels.archiveHint"),
            ),
        },
      ],
    });

  if (ws.isPending) return <Loading />;
  if (ws.isError) return <ErrorRetry onRetry={() => void ws.refetch()} />;

  return (
    <FlatList
      data={items}
      keyExtractor={(i) => (i.kind === "category" ? `c:${i.id ?? "_"}` : i.ch.id)}
      ListHeaderComponent={<Row title={t("admin.channels.newCategory")} icon="folder-open-outline" onPress={newCategory} />}
      renderItem={({ item }) =>
        item.kind === "category" ? (
          <SectionHeader title={item.name} action={{ label: t("admin.channels.add"), icon: "add", onPress: () => newChannel(item.id) }} />
        ) : (
          <Row title={item.ch.name} subtitle={item.ch.topic || undefined} icon={ICON[item.ch.channelType] ?? "chatbubble-outline"} onPress={() => edit(item.ch)} />
        )
      }
    />
  );
}
