/**
 * Root: fonts and the stored session load behind the splash screen, then the
 * cached queries (MMKV) render at once and refresh in the background.
 * Protected routes switch between sign-in and the app on auth state.
 */
import { Manrope_400Regular, Manrope_500Medium, Manrope_700Bold } from "@expo-google-fonts/manrope";
import { Syne_700Bold } from "@expo-google-fonts/syne";
import { PersistQueryClientProvider } from "@tanstack/react-query-persist-client";
import { useFonts } from "expo-font";
import { Stack } from "expo-router";
import * as SplashScreen from "expo-splash-screen";
import { StatusBar } from "expo-status-bar";
import { useEffect, useState } from "react";
import { GestureHandlerRootView } from "react-native-gesture-handler";
import { KeyboardProvider } from "react-native-keyboard-controller";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { persistable, persister, queryClient } from "@/lib/query";
import { RealtimeProvider } from "@/lib/realtime-provider";
import { loadSession, useAuth } from "@/lib/session";
import { colors, fonts } from "@/theme";

void SplashScreen.preventAutoHideAsync();

export default function RootLayout() {
  const [fontsLoaded] = useFonts({ Syne_700Bold, Manrope_400Regular, Manrope_500Medium, Manrope_700Bold });
  const status = useAuth((s) => s.status);
  const onboarded = useAuth((s) => s.user?.onboarding_completed ?? false);
  const [restored, setRestored] = useState(false);

  useEffect(() => {
    void loadSession();
  }, []);

  const ready = fontsLoaded && status !== "loading" && restored;
  useEffect(() => {
    if (ready) void SplashScreen.hideAsync();
  }, [ready]);

  return (
    <GestureHandlerRootView style={{ flex: 1, backgroundColor: colors.bg }}>
      <SafeAreaProvider>
        <KeyboardProvider>
          <PersistQueryClientProvider
            client={queryClient}
            persistOptions={{
              persister,
              maxAge: 24 * 60 * 60_000,
              buster: "1",
              dehydrateOptions: { shouldDehydrateQuery: (q) => q.state.status === "success" && persistable(q.queryKey) },
            }}
            onSuccess={() => setRestored(true)}
            onError={() => setRestored(true)}
          >
            <RealtimeProvider>
              <StatusBar style="light" />
              {ready ? (
                <Stack
                  screenOptions={{
                    headerStyle: { backgroundColor: colors.bg },
                    headerTintColor: colors.text,
                    headerTitleStyle: { fontFamily: fonts.bodyBold },
                    contentStyle: { backgroundColor: colors.bg },
                    animation: "slide_from_right",
                  }}
                >
                  <Stack.Protected guard={status === "signed-in" && onboarded}>
                    <Stack.Screen name="(app)" options={{ headerShown: false }} />
                  </Stack.Protected>
                  <Stack.Protected guard={status === "signed-in" && !onboarded}>
                    <Stack.Screen name="onboarding" options={{ headerShown: false }} />
                  </Stack.Protected>
                  <Stack.Protected guard={status !== "signed-in"}>
                    <Stack.Screen name="login" options={{ headerShown: false }} />
                    <Stack.Screen name="register" options={{ title: "" }} />
                    <Stack.Screen name="forgot" options={{ title: "" }} />
                  </Stack.Protected>
                </Stack>
              ) : null}
            </RealtimeProvider>
          </PersistQueryClientProvider>
        </KeyboardProvider>
      </SafeAreaProvider>
    </GestureHandlerRootView>
  );
}
