/**
 * Expo push on the phone (contracts/notification-push.md).
 *
 * - After sign-in: ask for the notification permission (Android 13+), get the
 *   Expo token and register it (PUT /v1/push-devices). The device id is kept
 *   so sign-out can remove it: the next person on this phone then gets
 *   pushes at once (a token in active use is never moved, 409).
 * - Pushes carry generic text; a tap reads the notification's target from
 *   the server, which re-checks access.
 */
import * as Device from "expo-device";
import * as Notifications from "expo-notifications";
import { AndroidImportance } from "expo-notifications";
import { getLocales } from "expo-localization";
import { Platform } from "react-native";
import { ApiError } from "./api";
import { notifications, pushDevices } from "./bff";
import { EXPO_PROJECT_ID } from "./config";
import { storage } from "./storage";

const DEVICE_KEY = "push.deviceId";

Notifications.setNotificationHandler({
  // In the foreground the realtime socket already updates the screen: no banner.
  handleNotification: async () => ({
    shouldShowBanner: false,
    shouldShowList: true,
    shouldPlaySound: false,
    shouldSetBadge: false,
  }),
});

export type PushStatus = "registered" | "denied" | "unavailable" | "in-use" | "error";

/** Registers this phone for pushes. Safe to call on every app start. */
export async function registerForPush(): Promise<PushStatus> {
  if (!Device.isDevice || !EXPO_PROJECT_ID) return "unavailable";
  if (Platform.OS === "android") {
    await Notifications.setNotificationChannelAsync("default", {
      name: "GLITCH",
      importance: AndroidImportance.HIGH,
      lightColor: "#7eb6ff",
    });
  }
  let { status } = await Notifications.getPermissionsAsync();
  if (status !== "granted") status = (await Notifications.requestPermissionsAsync()).status;
  if (status !== "granted") return "denied";
  try {
    const { data: token } = await Notifications.getExpoPushTokenAsync({ projectId: EXPO_PROJECT_ID });
    const locale = getLocales()[0]?.languageCode === "vi" ? "vi" : "en";
    const label = [Device.manufacturer, Device.modelName].filter(Boolean).join(" ").slice(0, 80);
    const device = await pushDevices.register(token, label, locale);
    storage.set(DEVICE_KEY, device.id);
    return "registered";
  } catch (err) {
    if (err instanceof ApiError && err.status === 409) return "in-use";
    return "error";
  }
}

/** Removes this phone's device before sign-out (best effort). */
export async function unregisterPush(): Promise<void> {
  const id = storage.getString(DEVICE_KEY);
  storage.remove(DEVICE_KEY);
  if (id) await pushDevices.remove(id).catch(() => undefined);
}

export type PushRoute =
  | { kind: "channel"; channelId: string; communityId: string | null }
  | { kind: "notifications" };

/** Where a tapped push should open (the server checks access again). */
export async function routeForPush(data: Record<string, unknown> | undefined): Promise<PushRoute> {
  const id = typeof data?.notification_id === "string" ? data.notification_id : null;
  if (!id) return { kind: "notifications" };
  try {
    const t = await notifications.target(id);
    void notifications.markRead(id).catch(() => undefined);
    if (t.channel_id) return { kind: "channel", channelId: t.channel_id, communityId: t.community_id };
  } catch {
    // No access any more or offline: the list explains.
  }
  return { kind: "notifications" };
}
