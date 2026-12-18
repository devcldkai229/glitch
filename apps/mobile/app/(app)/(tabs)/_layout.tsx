/** Bottom tabs with unread badges from the app shell and the DM inbox. */
import { Ionicons } from "@expo/vector-icons";
import { useQuery } from "@tanstack/react-query";
import { Tabs } from "expo-router";
import { t } from "@/i18n";
import { dms, getShell } from "@/lib/bff";
import { qk } from "@/lib/query";
import { colors, fonts } from "@/theme";

type IconName = keyof typeof Ionicons.glyphMap;
function icon(name: IconName) {
  return function TabIcon({ color, size }: { color: unknown; size: number }) {
    return <Ionicons name={name} size={size} color={color as string} />;
  };
}

export default function TabsLayout() {
  const unread = useQuery({ queryKey: qk.shell, queryFn: getShell, select: (s) => s.notifications?.unread ?? 0 });
  const dmUnread = useQuery({ queryKey: ["dms", "unread"], queryFn: dms.unread, select: (d) => d.conversations });
  const badge = (n: number | undefined) => (n && n > 0 ? (n > 99 ? "99+" : n) : undefined);

  return (
    <Tabs
      screenOptions={{
        headerStyle: { backgroundColor: colors.bg },
        headerTintColor: colors.text,
        headerTitleStyle: { fontFamily: fonts.display, fontSize: 20 },
        headerShadowVisible: false,
        tabBarStyle: { backgroundColor: colors.surface, borderTopColor: colors.border },
        tabBarActiveTintColor: colors.accent,
        tabBarInactiveTintColor: colors.muted,
        tabBarLabelStyle: { fontFamily: fonts.bodyMedium, fontSize: 11 },
        tabBarBadgeStyle: { backgroundColor: colors.unread, color: colors.bg, fontSize: 10 },
        sceneStyle: { backgroundColor: colors.bg },
      }}
    >
      <Tabs.Screen name="index" options={{ title: t("tabs.communities"), tabBarIcon: icon("planet-outline") }} />
      <Tabs.Screen
        name="messages"
        options={{ title: t("tabs.messages"), tabBarIcon: icon("chatbubbles-outline"), tabBarBadge: badge(dmUnread.data) }}
      />
      <Tabs.Screen
        name="notifications"
        options={{ title: t("tabs.notifications"), tabBarIcon: icon("notifications-outline"), tabBarBadge: badge(unread.data) }}
      />
      <Tabs.Screen name="profile" options={{ title: t("tabs.profile"), tabBarIcon: icon("person-circle-outline") }} />
    </Tabs>
  );
}
