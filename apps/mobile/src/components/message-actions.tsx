/**
 * The actions of one message, shared by the channel chat and threads. The
 * server decides what is allowed (pin needs a moderator, edit/delete the
 * author or a moderator); a 403 shows a message, nothing else changes.
 */
import * as Clipboard from "expo-clipboard";
import { Alert } from "react-native";
import type { MessageWire, ProfileWire } from "@glitch/client/messaging/wire";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { messaging, REPORT_REASONS, type ReportReason } from "@/lib/bff";
import { applyMessage } from "@/lib/history";
import { queryClient } from "@/lib/query";
import { showActionSheet, type SheetAction } from "./action-sheet";
import { isHidden, renderBody } from "./message-row";

function failed(err: unknown) {
  Alert.alert(err instanceof ApiError && err.status === 403 ? t("chat.errors.notAllowed") : t("common.error"));
}

/** After a change inside a thread, the thread view refetches. */
function refreshThreads() {
  void queryClient.invalidateQueries({ queryKey: ["thread"] });
}

function report(m: MessageWire) {
  showActionSheet({
    title: t("report.title"),
    actions: REPORT_REASONS.map((r: ReportReason) => ({
      label: t(`report.reasons.${r}`),
      onPress: () =>
        void messaging
          .report(m.channel_id, m.id, r)
          .then((res) => Alert.alert(res.already_reported ? t("report.already") : t("report.sent")))
          .catch(failed),
    })),
  });
}

export function messageActions(
  m: MessageWire,
  o: {
    me?: string;
    kind: "channel" | "dm" | "thread";
    profileOf: (id: string) => ProfileWire | undefined;
    reply?: () => void;
    edit?: () => void;
    thread?: () => void;
  },
): SheetAction[] {
  const mine = !!o.me && m.author_id === o.me;
  const out: SheetAction[] = [];
  if (o.reply) out.push({ label: t("actions.reply"), icon: "arrow-undo-outline", onPress: o.reply });
  if (o.thread) out.push({ label: m.thread ? t("actions.openThread") : t("actions.startThread"), icon: "chatbubbles-outline", onPress: o.thread });
  if (mine && isHidden(m)) {
    out.push({
      label: t("actions.appeal"),
      icon: "eye-outline",
      onPress: () => void messaging.appeal(m.channel_id, m.id).then(() => Alert.alert(t("actions.appealSent"))).catch(failed),
    });
  }
  if (mine && o.edit && m.body && !m.sticker) out.push({ label: t("actions.edit"), icon: "create-outline", onPress: o.edit });
  if (m.body) {
    out.push({
      label: t("actions.copy"),
      icon: "copy-outline",
      onPress: () => void Clipboard.setStringAsync(renderBody(m.body ?? "", o.profileOf)),
    });
  }
  if (o.kind === "channel") {
    out.push({
      label: m.pinned ? t("actions.unpin") : t("actions.pin"),
      icon: "pin-outline",
      onPress: () =>
        void messaging
          .pin(m.channel_id, m.id, !m.pinned)
          .then(() => {
            applyMessage(m.channel_id, { ...m, pinned: !m.pinned });
            void queryClient.invalidateQueries({ queryKey: ["pins", m.channel_id] });
          })
          .catch(failed),
    });
  }
  if (!mine && m.author_id && o.kind !== "dm") out.push({ label: t("actions.report"), icon: "flag-outline", onPress: () => report(m) });
  if (mine) {
    out.push({
      label: t("actions.delete"),
      icon: "trash-outline",
      destructive: true,
      onPress: () =>
        Alert.alert(t("actions.deleteConfirm"), "", [
          { text: t("common.cancel"), style: "cancel" },
          {
            text: t("actions.delete"),
            style: "destructive",
            onPress: () =>
              void messaging
                .remove(m.channel_id, m.id)
                .then((res) => {
                  applyMessage(m.channel_id, res, res.profiles);
                  if (o.kind === "thread") refreshThreads();
                })
                .catch(failed),
          },
        ]),
    });
  }
  return out;
}
