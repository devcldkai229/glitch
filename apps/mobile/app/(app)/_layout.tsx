/**
 * Signed-in area: registers the phone for pushes once, and opens the right
 * screen when a push is tapped (also when the tap launched the app).
 */
import * as Notifications from "expo-notifications";
import { Stack, useRouter } from "expo-router";
import { useEffect, useRef } from "react";
import { ActionSheetHost } from "@/components/action-sheet";
import { FxHost } from "@/components/fx-host";
import { PromptHost } from "@/components/prompt";
import { registerForPush, routeForPush } from "@/lib/push";
import { usePushStatus } from "@/lib/push-status";
import { colors, fonts } from "@/theme";

export default function AppLayout() {
  const router = useRouter();
  const handled = useRef<string | null>(null);
  const response = Notifications.useLastNotificationResponse();

  useEffect(() => {
    void registerForPush().then((s) => usePushStatus.setState({ status: s }));
  }, []);

  useEffect(() => {
    const id = response?.notification.request.identifier;
    if (!response || !id || handled.current === id) return;
    handled.current = id;
    void routeForPush(response.notification.request.content.data as Record<string, unknown>).then((r) => {
      if (r.kind === "channel") router.push({ pathname: "/chat/[id]", params: { id: r.channelId, kind: r.communityId ? "channel" : "dm" } });
      else router.push("/notifications");
    });
  }, [response, router]);

  return (
    <>
    <Stack
      screenOptions={{
        headerStyle: { backgroundColor: colors.bg },
        headerTintColor: colors.text,
        headerTitleStyle: { fontFamily: fonts.bodyBold },
        contentStyle: { backgroundColor: colors.bg },
        animation: "slide_from_right",
      }}
    >
      <Stack.Screen name="(tabs)" options={{ headerShown: false }} />
      <Stack.Screen name="community/[id]" options={{ title: "" }} />
      <Stack.Screen name="community/new" options={{ title: "" }} />
      <Stack.Screen name="community/admin/[id]" options={{ title: "" }} />
      <Stack.Screen name="community/admin/role" options={{ title: "" }} />
      <Stack.Screen name="community/admin/overrides" options={{ title: "" }} />
      <Stack.Screen name="community/ownership/[id]" options={{ title: "" }} />
      <Stack.Screen name="chat/[id]" options={{ title: "" }} />
      <Stack.Screen name="voice/[channelId]" options={{ title: "" }} />
      <Stack.Screen name="live/[broadcastId]" options={{ title: "" }} />
      <Stack.Screen name="live/studio" options={{ title: "" }} />
      <Stack.Screen name="catchup/[communityId]" options={{ title: "" }} />
      <Stack.Screen name="ask/[communityId]" options={{ title: "" }} />
      <Stack.Screen name="thread/[id]" options={{ title: "" }} />
      <Stack.Screen name="pins/[channelId]" options={{ title: "" }} />
      <Stack.Screen name="settings/profile" options={{ title: "" }} />
      <Stack.Screen name="settings/privacy" options={{ title: "" }} />
      <Stack.Screen name="explore/index" options={{ title: "" }} />
      <Stack.Screen name="explore/[id]" options={{ title: "" }} />
      <Stack.Screen name="user/[handle]" options={{ title: "" }} />
      <Stack.Screen name="friends" options={{ title: "" }} />
      <Stack.Screen name="search/[communityId]" options={{ title: "" }} />
      <Stack.Screen name="shop/index" options={{ title: "" }} />
      <Stack.Screen name="shop/[slug]" options={{ title: "" }} />
      <Stack.Screen name="studio" options={{ title: "" }} />
    </Stack>
    <ActionSheetHost />
    <PromptHost />
    <FxHost />
    </>
  );
}
