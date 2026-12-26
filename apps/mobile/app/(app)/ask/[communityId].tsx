/**
 * Ask AI (AI-2) for one community: the answer streams from POST
 * /api/bff/ask (expo/fetch), `[E#]` markers become tappable sources that
 * open the channel. Leaving the screen aborts the stream, which stops the
 * generation in Search.
 */
import { Stack, useLocalSearchParams, useRouter } from "expo-router";
import { useEffect, useRef, useState } from "react";
import { ActivityIndicator, Pressable, ScrollView, StyleSheet, Text, TextInput, View } from "react-native";
import { KeyboardAvoidingView } from "react-native-keyboard-controller";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { splitCitations } from "@glitch/client/search/sse";
import { Body, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { api, ApiError } from "@/lib/api";
import { streamSse } from "@/lib/stream";
import { colors, fonts, radius, space } from "@/theme";

type Evidence = { id: string; message_id: string; channel_id: string; seq: number; snippet: string };
type Done = { state: "ANSWERED" | "ABSTAINED" | "DENIED" | "FAILED" | "CANCELLED"; citations?: { ref: string; channel_id: string }[] };

export default function Ask() {
  const { communityId } = useLocalSearchParams<{ communityId: string }>();
  const router = useRouter();
  const insets = useSafeAreaInsets();
  const [question, setQuestion] = useState("");
  const [answer, setAnswer] = useState("");
  const [evidence, setEvidence] = useState<Evidence[]>([]);
  const [state, setState] = useState<"idle" | "streaming" | Done["state"] | "error">("idle");
  const [askId, setAskId] = useState<string | null>(null);
  const [rated, setRated] = useState<1 | -1 | null>(null);
  const abort = useRef<AbortController | null>(null);
  const pending = useRef("");
  const flushTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => () => abort.current?.abort(), []);

  // Tokens arrive many per second: append them at most every 50 ms.
  const pushDelta = (text: string) => {
    pending.current += text;
    if (flushTimer.current) return;
    flushTimer.current = setTimeout(() => {
      flushTimer.current = null;
      const chunk = pending.current;
      pending.current = "";
      setAnswer((a) => a + chunk);
    }, 50);
  };

  const ask = async () => {
    const q = question.trim();
    if (!q || state === "streaming") return;
    abort.current?.abort();
    const ctl = new AbortController();
    abort.current = ctl;
    setAnswer("");
    setEvidence([]);
    setRated(null);
    setAskId(null);
    setState("streaming");
    let finished = false;
    try {
      await streamSse(
        "POST",
        "/api/bff/ask",
        { community_id: communityId, question: q },
        (ev, data) => {
          const d = data as Record<string, unknown>;
          if (ev.event === "meta") setAskId(typeof d.ask_id === "string" ? d.ask_id : null);
          else if (ev.event === "evidence") setEvidence((d.items as Evidence[]) ?? []);
          else if (ev.event === "delta" && typeof d.text === "string") pushDelta(d.text);
          else if (ev.event === "done") {
            finished = true;
            setState((d as Done).state ?? "FAILED");
          }
        },
        ctl.signal,
      );
      if (!finished && !ctl.signal.aborted) setState("FAILED");
    } catch (err) {
      setState(err instanceof ApiError && err.status === 403 ? "DENIED" : "error");
    }
  };

  const stop = () => {
    abort.current?.abort();
    setState("CANCELLED");
  };

  const rate = (r: 1 | -1) => {
    if (!askId || rated) return;
    setRated(r);
    void api("POST", `/api/gw/search/v1/ask/${encodeURIComponent(askId)}/feedback`, { body: { rating: r } }).catch(() => undefined);
  };

  const byRef = new Map(evidence.map((e, i) => [`E${i + 1}`, e]));
  const openSource = (e: Evidence) => router.push({ pathname: "/chat/[id]", params: { id: e.channel_id, kind: "channel" } });

  return (
    <KeyboardAvoidingView behavior="padding" style={styles.flex}>
      <Stack.Screen options={{ title: t("ask.title") }} />
      <ScrollView contentContainerStyle={styles.content} keyboardShouldPersistTaps="handled">
        {state === "idle" ? <Muted>{t("ask.hint")}</Muted> : null}
        {state === "streaming" && !answer ? (
          <View style={styles.row}>
            <ActivityIndicator color={colors.accent} />
            <Muted>{t("ask.thinking")}</Muted>
          </View>
        ) : null}
        {answer ? (
          <Text style={styles.answer} selectable>
            {splitCitations(answer).map((p, i) => {
              if (p.kind === "text") return p.text;
              const e = byRef.get(p.ref);
              return (
                <Text key={i} style={styles.cite} onPress={e ? () => openSource(e) : undefined}>
                  [{p.ref.slice(1)}]
                </Text>
              );
            })}
          </Text>
        ) : null}
        {state === "ABSTAINED" ? <Body>{t("ask.abstained")}</Body> : null}
        {state === "DENIED" ? <Body>{t("ask.denied")}</Body> : null}
        {state === "FAILED" || state === "error" ? <Body style={{ color: colors.danger }}>{t("ask.failed")}</Body> : null}
        {evidence.length > 0 ? (
          <View style={styles.sources}>
            <Text style={styles.sourcesTitle}>{t("ask.sources")}</Text>
            {evidence.map((e, i) => (
              <Pressable key={e.id} onPress={() => openSource(e)} style={styles.source} accessibilityRole="link">
                <Text style={styles.sourceRef}>{i + 1}</Text>
                <Text style={styles.sourceText} numberOfLines={3}>
                  {e.snippet}
                </Text>
              </Pressable>
            ))}
          </View>
        ) : null}
        {state === "ANSWERED" && askId ? (
          <View style={styles.row}>
            <Pressable onPress={() => rate(1)} style={[styles.chip, rated === 1 && styles.chipOn]} accessibilityRole="button">
              <Text style={styles.chipText}>👍 {t("ask.helpful")}</Text>
            </Pressable>
            <Pressable onPress={() => rate(-1)} style={[styles.chip, rated === -1 && styles.chipOn]} accessibilityRole="button">
              <Text style={styles.chipText}>👎 {t("ask.notHelpful")}</Text>
            </Pressable>
          </View>
        ) : null}
      </ScrollView>
      <View style={[styles.inputRow, { paddingBottom: insets.bottom + space.sm }]}>
        <TextInput
          value={question}
          onChangeText={setQuestion}
          placeholder={t("ask.placeholder")}
          placeholderTextColor={colors.muted}
          style={styles.input}
          maxLength={500}
          returnKeyType="send"
          onSubmitEditing={ask}
          accessibilityLabel={t("ask.placeholder")}
        />
        <Pressable
          onPress={state === "streaming" ? stop : ask}
          style={styles.button}
          accessibilityRole="button"
          accessibilityLabel={state === "streaming" ? t("ask.stop") : t("ask.submit")}
        >
          <Text style={styles.buttonText}>{state === "streaming" ? t("ask.stop") : t("ask.submit")}</Text>
        </Pressable>
      </View>
    </KeyboardAvoidingView>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  content: { padding: space.lg, gap: space.md },
  row: { flexDirection: "row", alignItems: "center", gap: space.sm, flexWrap: "wrap" },
  answer: { color: colors.text, fontFamily: fonts.body, fontSize: 16, lineHeight: 24 },
  cite: { color: colors.accent, fontFamily: fonts.bodyBold },
  sources: { gap: space.sm, marginTop: space.md },
  sourcesTitle: { color: colors.muted, fontFamily: fonts.bodyBold, fontSize: 12, letterSpacing: 1 },
  source: { flexDirection: "row", gap: space.sm, padding: space.md, backgroundColor: colors.surface, borderRadius: radius.md },
  sourceRef: { color: colors.accent, fontFamily: fonts.bodyBold, width: 18 },
  sourceText: { flex: 1, color: colors.text, fontFamily: fonts.body, fontSize: 14 },
  chip: { borderWidth: 1, borderColor: colors.border, borderRadius: radius.pill, paddingHorizontal: space.md, paddingVertical: 6 },
  chipOn: { borderColor: colors.accent, backgroundColor: colors.surface2 },
  chipText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
  inputRow: {
    flexDirection: "row",
    gap: space.sm,
    paddingHorizontal: space.sm,
    paddingTop: space.sm,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border,
  },
  input: {
    flex: 1,
    minHeight: 44,
    borderRadius: radius.lg,
    backgroundColor: colors.surface,
    color: colors.text,
    fontFamily: fonts.body,
    fontSize: 15,
    paddingHorizontal: space.md,
  },
  button: { minWidth: 64, height: 44, borderRadius: 22, backgroundColor: colors.accent, alignItems: "center", justifyContent: "center", paddingHorizontal: space.md },
  buttonText: { color: colors.bg, fontFamily: fonts.bodyBold },
});
