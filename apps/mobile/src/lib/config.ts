import Constants from "expo-constants";
import * as Application from "expo-application";
import { Platform } from "react-native";

/**
 * The BFF origin. EXPO_PUBLIC_BFF_URL wins (Wi-Fi testing with the PC's LAN
 * address); otherwise app.json extra.bffUrl (localhost, with adb reverse).
 */
export const BFF_URL: string = (
  process.env.EXPO_PUBLIC_BFF_URL ||
  (Constants.expoConfig?.extra?.bffUrl as string | undefined) ||
  "http://localhost:3000"
).replace(/\/+$/, "");

/** "GLITCH-Mobile/<version> (Android <release>)": Identity labels the session with it. */
export const USER_AGENT = `GLITCH-Mobile/${Application.nativeApplicationVersion ?? "0"} (${
  Platform.OS === "android" ? "Android" : Platform.OS
} ${String(Platform.Version)})`;

/** Expo project id, needed for push tokens (set by `eas init`). Null: push is off. */
export const EXPO_PROJECT_ID: string | null =
  (Constants.expoConfig?.extra?.eas?.projectId as string | undefined) ?? Constants.easConfig?.projectId ?? null;

/** Custom scheme of the Google sign-in return (contracts/mobile-session.md). */
export const APP_SCHEME = "glitch";
