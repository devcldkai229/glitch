/** Channel or DM chat (route params: id, kind, title). Channels link their pins. */
import { Ionicons } from "@expo/vector-icons";
import { Stack, useLocalSearchParams, useRouter } from "expo-router";
import { Pressable } from "react-native";
import { ChatView } from "@/components/chat-view";
import { t } from "@/i18n";
import { colors } from "@/theme";

export default function Chat() {
  const { id, kind, title } = useLocalSearchParams<{ id: string; kind?: string; title?: string }>();
  const router = useRouter();
  const k = kind === "dm" ? "dm" : "channel";
  const name = title ?? "";
  return (
    <>
      <Stack.Screen
        options={{
          title: k === "channel" && name ? `# ${name}` : name,
          headerRight:
            k === "channel"
              ? () => (
                  <Pressable
                    onPress={() => router.push({ pathname: "/pins/[channelId]", params: { channelId: id } })}
                    hitSlop={8}
                    accessibilityRole="button"
                    accessibilityLabel={t("pins.title")}
                  >
                    <Ionicons name="pin-outline" size={22} color={colors.text} />
                  </Pressable>
                )
              : undefined,
        }}
      />
      <ChatView key={id} channelId={id} title={name} kind={k} />
    </>
  );
}
