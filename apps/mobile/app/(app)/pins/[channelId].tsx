/** Pinned messages of a channel (newest pin first). Long press to unpin. */
import { FlashList } from "@shopify/flash-list";
import { useQuery } from "@tanstack/react-query";
import { Stack, useLocalSearchParams } from "expo-router";
import { useCallback } from "react";
import { StyleSheet, View } from "react-native";
import type { MessageWire } from "@glitch/client/messaging/wire";
import { showActionSheet } from "@/components/action-sheet";
import { messageActions } from "@/components/message-actions";
import { MessageRow } from "@/components/message-row";
import { Empty, ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { messaging } from "@/lib/bff";
import { useAuth } from "@/lib/session";
import { colors } from "@/theme";

export default function Pins() {
  const { channelId } = useLocalSearchParams<{ channelId: string }>();
  const me = useAuth((s) => s.user?.id);
  const q = useQuery({ queryKey: ["pins", channelId], queryFn: () => messaging.pins(channelId) });
  const profiles = q.data?.profiles;
  const profileOf = useCallback((id: string) => profiles?.[id], [profiles]);
  const onLongPress = useCallback(
    (m: MessageWire) => showActionSheet({ actions: messageActions(m, { me, kind: "channel", profileOf }) }),
    [me, profileOf],
  );
  const renderItem = useCallback(
    ({ item }: { item: { message: MessageWire } }) => (
      <MessageRow
        msg={item.message}
        head
        author={item.message.author_id ? profileOf(item.message.author_id) : undefined}
        profileOf={profileOf}
        onLongPress={onLongPress}
        onReact={() => undefined}
      />
    ),
    [onLongPress, profileOf],
  );
  return (
    <View style={styles.flex}>
      <Stack.Screen options={{ title: t("pins.title") }} />
      {q.isPending ? (
        <Loading />
      ) : q.isError ? (
        <ErrorRetry onRetry={() => void q.refetch()} />
      ) : (
        <FlashList
          data={q.data.items}
          renderItem={renderItem}
          keyExtractor={(i) => i.message.id}
          ListEmptyComponent={<Empty title={t("pins.empty")} />}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({ flex: { flex: 1, backgroundColor: colors.bg } });
