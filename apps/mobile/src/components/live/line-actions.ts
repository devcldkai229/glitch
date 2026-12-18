/**
 * The moderation menu of one live chat line (long press), for the stage
 * (host, cohost) and moderators: delete, time out, ban from chat, remove from
 * the live; the host also appoints or removes moderators. Broadcast Control
 * checks the caller's role again.
 */
import type { ChatLine } from "@glitch/client/live/chat";
import { Alert } from "react-native";
import { showActionSheet, type SheetAction } from "@/components/action-sheet";
import { t } from "@/i18n";
import { liveMod, TIMEOUTS, type ModerateBody } from "@/lib/live-mod";

const span = (s: number) => (s < 3600 ? t("liveMod.minutes", { n: s / 60 }) : t("liveMod.hours", { n: s / 3600 }));

export function openLineActions(o: {
  broadcastId: string;
  line: ChatLine;
  name: string;
  /** Lane role of the caller. */
  role: string;
  /** Whether the author is a moderator now (host menu only). */
  isMod?: boolean;
  remove: (id: string) => boolean;
  me?: string;
}) {
  const { broadcastId, line, name, role } = o;
  const stage = role === "HOST" || role === "COHOST";
  if (!stage && role !== "MODERATOR") return;
  if (line.user_id === o.me || line.role === "HOST") return;
  const run = (body: ModerateBody, ok: string) =>
    void liveMod
      .moderate(broadcastId, { ...body, user_id: line.user_id })
      .then(() => Alert.alert(ok))
      .catch(() => Alert.alert(t("liveMod.failed")));
  const actions: SheetAction[] = [];
  if (!line.gift) actions.push({ label: t("liveMod.deleteLine"), icon: "trash-outline", onPress: () => void o.remove(line.id) });
  for (const s of TIMEOUTS) actions.push({ label: t("liveMod.timeoutFor", { time: span(s) }), icon: "time-outline", onPress: () => run({ action: "TIMEOUT_CHAT", duration_seconds: s }, t("liveMod.timedOut", { name })) });
  actions.push({ label: t("liveMod.banChat", { name }), icon: "chatbox-ellipses-outline", onPress: () => run({ action: "BAN_CHAT" }, t("liveMod.banned", { name })) });
  actions.push({ label: t("liveMod.removeViewer", { name }), icon: "person-remove-outline", destructive: true, onPress: () => run({ action: "BAN_WATCH" }, t("liveMod.removed", { name })) });
  if (role === "HOST") {
    const mod = o.isMod ?? line.role === "MODERATOR";
    actions.push({
      label: t(mod ? "liveMod.removeMod" : "liveMod.makeMod"),
      icon: mod ? "shield-outline" : "shield-checkmark-outline",
      onPress: () =>
        void liveMod
          .setModerator(broadcastId, line.user_id, !mod)
          .then(() => Alert.alert(t(mod ? "liveMod.modRemoved" : "liveMod.modAdded", { name })))
          .catch(() => Alert.alert(t("liveMod.failed"))),
    });
  }
  showActionSheet({ title: line.text ? `${name}: ${line.text}` : name, actions });
}
