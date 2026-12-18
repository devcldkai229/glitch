/** Channel or DM chat (route params: id, kind, title). */
import { Stack, useLocalSearchParams } from "expo-router";
import { ChatView } from "@/components/chat-view";

export default function Chat() {
  const { id, kind, title } = useLocalSearchParams<{ id: string; kind?: string; title?: string }>();
  const k = kind === "dm" ? "dm" : "channel";
  const name = title ?? "";
  return (
    <>
      <Stack.Screen options={{ title: k === "channel" && name ? `# ${name}` : name }} />
      <ChatView key={id} channelId={id} title={name} kind={k} />
    </>
  );
}
