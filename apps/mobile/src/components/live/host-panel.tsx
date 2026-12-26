/**
 * The host's panel during a live, as a bottom sheet with two tabs:
 * - Goal (GL-ADR-046): the current goal, set a new one by gifts (up to 5,
 *   with counts) or by Coins, end it.
 * - Moderation (GL-ADR-045/048): slow mode, gifts on/off, moderators the host
 *   appointed, restricted viewers with a way to lift each restriction.
 * Per-line actions (delete, timeout, ban, remove, moderator) are on a long
 * press of a chat line in the studio.
 */
import { refKey, type Gift } from "@glitch/client/live/flares";
import { useState } from "react";
import { Alert, Modal, Pressable, ScrollView, StyleSheet, Switch, Text, TextInput, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Avatar } from "@/components/avatar";
import { Button, Loading, Muted } from "@/components/ui";
import { shortTime, t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { useGiftEffects, useGifts, useLiveNames } from "@/lib/live";
import { liveMod, MAX_GOAL_GIFTS, SLOW_MODES, useLiveBoard, useModeration, type Restriction } from "@/lib/live-mod";
import { colors, fonts, radius, space } from "@/theme";
import { GiftThumb } from "./gift-sheet";
import { pickName } from "./gift-overlay";
import { GoalBar } from "./goal-bar";

type Tab = "goal" | "mod";

export function HostPanel({ broadcastId, open, onClose, giftsOn }: { broadcastId: string; open: boolean; onClose: () => void; giftsOn: boolean }) {
  const insets = useSafeAreaInsets();
  const [tab, setTab] = useState<Tab>("goal");
  return (
    <Modal visible={open} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent navigationBarTranslucent>
      <Pressable style={styles.backdrop} onPress={onClose} accessibilityLabel={t("common.close")} />
      <View style={[styles.sheet, { paddingBottom: insets.bottom + space.md }]}>
        <View style={styles.grabber} />
        <View style={styles.tabs} accessibilityRole="tablist">
          {(["goal", "mod"] as Tab[]).map((k) => (
            <Pressable key={k} onPress={() => setTab(k)} style={[styles.tab, tab === k && styles.tabOn]} accessibilityRole="tab" accessibilityState={{ selected: tab === k }}>
              <Text style={[styles.tabText, tab === k && styles.tabTextOn]}>{t(k === "goal" ? "liveGoal.tab" : "liveMod.tab")}</Text>
            </Pressable>
          ))}
        </View>
        <ScrollView contentContainerStyle={styles.body} keyboardShouldPersistTaps="handled">
          {open && tab === "goal" ? <GoalTab id={broadcastId} giftsOn={giftsOn} /> : null}
          {open && tab === "mod" ? <ModTab id={broadcastId} /> : null}
        </ScrollView>
      </View>
    </Modal>
  );
}

const failed = (err: unknown) =>
  Alert.alert(err instanceof ApiError && err.code === "not_live" ? t("liveGoal.notLive") : t("liveMod.failed"));

function GoalTab({ id, giftsOn }: { id: string; giftsOn: boolean }) {
  const board = useLiveBoard(id);
  const gifts = useGifts();
  const effects = useGiftEffects((gifts.data?.items ?? []).map((g) => g.effect));
  const [mode, setMode] = useState<"gifts" | "coins">("gifts");
  const [title, setTitle] = useState("");
  const [target, setTarget] = useState("");
  const [picked, setPicked] = useState<{ gift: Gift; qty: number }[]>([]);
  const [busy, setBusy] = useState(false);
  const goal = board.data?.goal ?? null;
  const nameOf = (sku: string) => pickName(gifts.data?.items.find((g) => g.sku === sku)?.name) || sku;
  const n = Number(target);
  const titleOk = title.trim().length > 0 && title.trim().length <= 60;
  const valid = titleOk && (mode === "coins" ? Number.isInteger(n) && n >= 1 && n <= 10_000_000 : picked.length > 0);

  const toggle = (g: Gift) =>
    setPicked((xs) => (xs.some((x) => x.gift.id === g.id) ? xs.filter((x) => x.gift.id !== g.id) : xs.length >= MAX_GOAL_GIFTS ? xs : [...xs, { gift: g, qty: 1 }]));
  const step = (gid: string, d: number) => setPicked((xs) => xs.map((x) => (x.gift.id === gid ? { ...x, qty: Math.max(1, Math.min(100_000, x.qty + d)) } : x)));

  const save = async () => {
    if (!valid) return;
    setBusy(true);
    try {
      await liveMod.setGoal(
        id,
        mode === "coins" ? { title: title.trim(), target_coins: n } : { title: title.trim(), items: picked.map((x) => ({ gift_id: x.gift.id, quantity: x.qty })) },
      );
      setTitle("");
      setTarget("");
      setPicked([]);
    } catch (err) {
      failed(err);
    } finally {
      setBusy(false);
    }
  };

  if (!giftsOn) return <Muted>{t("liveGoal.giftsOff")}</Muted>;
  return (
    <View style={styles.gap}>
      {board.isPending ? <Loading /> : goal ? <GoalBar goal={goal} giftName={nameOf} /> : <Muted>{t("liveGoal.none")}</Muted>}
      {goal ? <Button label={t("liveGoal.end")} variant="secondary" onPress={() => void liveMod.endGoal(id).catch(failed)} /> : null}
      <Text style={styles.h}>{goal ? t("liveGoal.replace") : t("liveGoal.new")}</Text>
      <View style={styles.row}>
        {(["gifts", "coins"] as const).map((m) => (
          <Pressable key={m} onPress={() => setMode(m)} style={[styles.chip, mode === m && styles.chipOn]} accessibilityRole="radio" accessibilityState={{ checked: mode === m }}>
            <Text style={[styles.chipText, mode === m && styles.chipTextOn]}>{t(m === "gifts" ? "liveGoal.byGifts" : "liveGoal.byCoins")}</Text>
          </Pressable>
        ))}
      </View>
      <TextInput style={styles.input} value={title} onChangeText={setTitle} maxLength={60} placeholder={t("liveGoal.name")} placeholderTextColor={colors.muted} accessibilityLabel={t("liveGoal.name")} />
      {mode === "coins" ? (
        <TextInput
          style={styles.input}
          value={target}
          onChangeText={(v) => setTarget(v.replace(/\D/g, "").slice(0, 8))}
          keyboardType="number-pad"
          placeholder={t("liveGoal.target")}
          placeholderTextColor={colors.muted}
          accessibilityLabel={t("liveGoal.target")}
        />
      ) : (
        <>
          <Muted>{t("liveGoal.pick", { n: MAX_GOAL_GIFTS })}</Muted>
          <View style={styles.grid}>
            {(gifts.data?.items ?? []).map((g) => {
              const on = picked.some((x) => x.gift.id === g.id);
              return (
                <Pressable key={g.id} onPress={() => toggle(g)} style={[styles.gift, on && styles.giftOn]} accessibilityRole="checkbox" accessibilityState={{ checked: on }} accessibilityLabel={pickName(g.name)}>
                  <GiftThumb effect={effects.data?.[refKey(g.effect)]} />
                  <Text style={styles.giftName} numberOfLines={1}>
                    {pickName(g.name)}
                  </Text>
                </Pressable>
              );
            })}
          </View>
          {picked.map((x) => (
            <View key={x.gift.id} style={styles.qtyRow}>
              <Text style={styles.qtyName} numberOfLines={1}>
                {pickName(x.gift.name)}
              </Text>
              <Pressable onPress={() => step(x.gift.id, -1)} style={styles.qtyBtn} accessibilityRole="button" accessibilityLabel="-1">
                <Text style={styles.qtyBtnText}>−</Text>
              </Pressable>
              <Text style={styles.qty}>{x.qty}</Text>
              <Pressable onPress={() => step(x.gift.id, 1)} style={styles.qtyBtn} accessibilityRole="button" accessibilityLabel="+1">
                <Text style={styles.qtyBtnText}>+</Text>
              </Pressable>
              <Pressable onPress={() => step(x.gift.id, 10)} style={styles.qtyBtn} accessibilityRole="button" accessibilityLabel="+10">
                <Text style={styles.qtyBtnText}>+10</Text>
              </Pressable>
            </View>
          ))}
        </>
      )}
      <Button label={busy ? t("common.loading") : t("liveGoal.save")} onPress={() => void save()} disabled={!valid || busy} />
    </View>
  );
}

function ModTab({ id }: { id: string }) {
  const q = useModeration(id);
  const st = q.data;
  const names = useLiveNames([...(st?.moderators ?? []), ...(st?.restricted ?? []).map((r) => r.user_id)]);
  const name = (uid: string) => names.data?.[uid]?.displayName ?? "…";
  const seed = (uid: string) => names.data?.[uid]?.avatarSeed ?? null;
  const act = (p: Promise<unknown>) => void p.catch(failed);
  const label = (r: Restriction) =>
    r.action === "TIMEOUT_CHAT" && r.until ? t("liveMod.timeoutUntil", { time: shortTime(r.until) }) : r.kind === "WATCH" ? t("liveMod.removedLabel") : t("liveMod.chatBanned");

  if (q.isPending) return <Loading />;
  if (!st) return <Muted>{t("liveMod.failed")}</Muted>;
  return (
    <View style={styles.gap}>
      <Text style={styles.h}>{t("liveMod.slowMode")}</Text>
      <View style={styles.row}>
        {SLOW_MODES.map((s) => (
          <Pressable
            key={s}
            onPress={() => act(liveMod.moderate(id, { action: "SLOW_MODE", seconds: s }))}
            style={[styles.chip, st.slow_mode_seconds === s && styles.chipOn]}
            accessibilityRole="radio"
            accessibilityState={{ checked: st.slow_mode_seconds === s }}
          >
            <Text style={[styles.chipText, st.slow_mode_seconds === s && styles.chipTextOn]}>{s === 0 ? t("liveMod.off") : `${s}s`}</Text>
          </Pressable>
        ))}
      </View>
      {st.gifts_allowed ? (
        <View style={styles.switchRow}>
          <Text style={styles.switchLabel}>{t("liveMod.gifts")}</Text>
          <Switch
            value={st.gifts_enabled}
            onValueChange={(on) => act(liveMod.moderate(id, { action: on ? "ENABLE_GIFTS" : "DISABLE_GIFTS" }))}
            trackColor={{ true: colors.accent, false: colors.border }}
            accessibilityLabel={t("liveMod.gifts")}
          />
        </View>
      ) : null}

      <Text style={styles.h}>{t("liveMod.moderators")}</Text>
      {st.moderators.length === 0 ? <Muted>{t("liveMod.noModerators")}</Muted> : null}
      {st.moderators.map((uid) => (
        <View key={uid} style={styles.person}>
          <Avatar name={name(uid)} seed={seed(uid)} size={30} />
          <Text style={styles.personName} numberOfLines={1}>
            {name(uid)}
          </Text>
          <SmallAction label={t("liveMod.removeMod")} onPress={() => act(liveMod.setModerator(id, uid, false))} />
        </View>
      ))}
      <Muted style={styles.small}>{t("liveMod.howTo")}</Muted>

      <Text style={styles.h}>{t("liveMod.restricted")}</Text>
      {st.restricted.length === 0 ? <Muted>{t("liveMod.noRestricted")}</Muted> : null}
      {st.restricted.map((r) => (
        <View key={`${r.user_id}-${r.kind}`} style={styles.person}>
          <Avatar name={name(r.user_id)} seed={seed(r.user_id)} size={30} />
          <View style={styles.flex}>
            <Text style={styles.personName} numberOfLines={1}>
              {name(r.user_id)}
            </Text>
            <Muted style={styles.small}>{label(r)}</Muted>
          </View>
          <SmallAction label={t("liveMod.lift")} onPress={() => act(liveMod.moderate(id, { action: r.kind === "WATCH" ? "UNBAN_WATCH" : "UNBAN_CHAT", user_id: r.user_id }))} />
        </View>
      ))}
    </View>
  );
}

function SmallAction({ label, onPress }: { label: string; onPress: () => void }) {
  return (
    <Pressable onPress={onPress} style={styles.small2} accessibilityRole="button" hitSlop={4}>
      <Text style={styles.small2Text}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1 },
  backdrop: { flex: 1, backgroundColor: "rgba(0,0,0,0.4)" },
  sheet: { backgroundColor: colors.surface, borderTopLeftRadius: radius.lg, borderTopRightRadius: radius.lg, paddingTop: space.sm, maxHeight: "80%" },
  grabber: { alignSelf: "center", width: 36, height: 4, borderRadius: 2, backgroundColor: colors.border, marginBottom: space.sm },
  tabs: { flexDirection: "row", gap: space.sm, paddingHorizontal: space.lg, paddingBottom: space.sm },
  tab: { paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, backgroundColor: colors.surface2 },
  tabOn: { backgroundColor: colors.accent },
  tabText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  tabTextOn: { color: colors.bg },
  body: { paddingHorizontal: space.lg, paddingBottom: space.lg },
  gap: { gap: space.sm },
  h: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 14, marginTop: space.sm },
  row: { flexDirection: "row", flexWrap: "wrap", gap: space.sm },
  chip: { paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, borderWidth: 1, borderColor: colors.border },
  chipOn: { backgroundColor: colors.text, borderColor: colors.text },
  chipText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
  chipTextOn: { color: colors.bg },
  input: { minHeight: 44, borderRadius: radius.md, borderWidth: 1, borderColor: colors.border, backgroundColor: colors.bg, color: colors.text, fontFamily: fonts.body, fontSize: 15, paddingHorizontal: space.md },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: space.xs },
  gift: { width: "23.5%", alignItems: "center", padding: 4, borderRadius: radius.md, minHeight: 80, justifyContent: "center" },
  giftOn: { backgroundColor: "rgba(244,63,94,0.15)", borderWidth: 2, borderColor: "#f43f5e" },
  giftName: { color: colors.text, fontFamily: fonts.body, fontSize: 11 },
  qtyRow: { flexDirection: "row", alignItems: "center", gap: space.sm },
  qtyName: { flex: 1, color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  qtyBtn: { minWidth: 34, height: 30, borderRadius: radius.sm, backgroundColor: colors.surface2, alignItems: "center", justifyContent: "center", paddingHorizontal: 6 },
  qtyBtnText: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 14 },
  qty: { color: colors.text, fontFamily: fonts.bodyBold, fontSize: 15, minWidth: 34, textAlign: "center" },
  switchRow: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", marginTop: space.sm },
  switchLabel: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  person: { flexDirection: "row", alignItems: "center", gap: space.sm, minHeight: 44 },
  personName: { flex: 1, color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
  small: { fontSize: 12 },
  small2: { paddingHorizontal: space.md, paddingVertical: 6, borderRadius: radius.pill, backgroundColor: colors.surface2 },
  small2Text: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13 },
});
