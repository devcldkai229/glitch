/**
 * The gift sheet (GL-ADR-042/043/058) on the phone: Coin balance, the daily
 * free Coins, a grid of gifts, quantity and Send. Coins are only spent here:
 * there is no top-up in the app (owner decision 2026-12-18), only a line that
 * points to the website. One Idempotency-Key per intent, reused after a lost
 * answer (payments/idempotency), so a retry never charges twice.
 */
import { GIFT_QUANTITIES, type Gift, type GiftEffect } from "@glitch/client/live/flares";
import { intentKey, outcomeOf, retireKey } from "@glitch/client/payments/idempotency";
import { refKey } from "@glitch/client/live/flares";
import { Ionicons } from "@expo/vector-icons";
import { Image } from "expo-image";
import { memo, useRef, useState } from "react";
import { ActivityIndicator, FlatList, Modal, Pressable, StyleSheet, Text, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { t } from "@/i18n";
import { ApiError, sessionHeaders } from "@/lib/api";
import { memoryKeyStore, useClaimDaily, useGiftEffects, useGifts, useSendGift, useWallet, type Broadcast } from "@/lib/live";
import { colors, fonts, radius, space } from "@/theme";
import { Sprite } from "../sprite";
import { isSvgaKey, isVideoKey, videoPosterUrl } from "../svga-movie";
import { pickName } from "./gift-overlay";

const fmt = (n: number) => n.toLocaleString();

/** A gift's still picture (no WebView per tile: SVGA gifts show the gift icon). */
export const GiftThumb = memo(function GiftThumb({ effect }: { effect?: GiftEffect }) {
  const asset = effect?.render.asset;
  if (!asset || isSvgaKey(asset)) return <Ionicons name="gift" size={28} color={colors.accent} />;
  if (isVideoKey(asset)) {
    const uri = videoPosterUrl(asset);
    return uri ? <Image source={{ uri, headers: sessionHeaders() }} style={styles.thumbImg} contentFit="contain" /> : null;
  }
  return <Sprite asset={asset} target={52} mode="static" />;
});

function errorText(err: unknown): string {
  const code = err instanceof ApiError ? err.code : "";
  switch (code) {
    case "insufficient_credits":
      return t("live.insufficient");
    case "gifts_disabled":
      return t("live.giftsOff");
    case "not_live":
      return t("live.notLiveNow");
    case "no_voucher":
      return t("live.noVoucher");
    case "idempotency_conflict":
      return t("live.conflict");
    default:
      return t("live.giftFailed");
  }
}

export function GiftSheet({ broadcast, open, onClose }: { broadcast: Broadcast; open: boolean; onClose: () => void }) {
  const insets = useSafeAreaInsets();
  const host = broadcast.role === "HOST";
  const usable = open && !host && broadcast.gifts_enabled;
  const wallet = useWallet(usable);
  const gifts = useGifts(usable);
  const effects = useGiftEffects((gifts.data?.items ?? []).map((g) => g.effect));
  const claim = useClaimDaily();
  const send = useSendGift(broadcast.id);
  const [selected, setSelected] = useState<Gift | null>(null);
  const [qty, setQty] = useState<number>(1);
  const [message, setMessage] = useState<string | null>(null);
  const busy = useRef(false);

  const w = wallet.data;
  const free = (g: Gift) => w?.vouchers?.find((v) => v.gift_sku === g.sku)?.uses_left ?? 0;
  const useFree = selected ? free(selected) > 0 : false;
  const amount = useFree ? 1 : qty;
  const total = selected && !useFree ? selected.price * qty : 0;
  const short = Boolean(selected) && !useFree && (w ? w.balance < total : true);
  const scope = `gift:${broadcast.id}`;

  const doSend = async () => {
    if (!selected || busy.current) return;
    busy.current = true;
    setMessage(null);
    const key = intentKey(memoryKeyStore, scope, `${selected.id}|${amount}|${useFree}`);
    try {
      const r = await send.mutateAsync({ gift: selected, quantity: amount, key, voucher: useFree });
      retireKey(memoryKeyStore, scope);
      setMessage(t("live.sent", { qty: r.quantity, gift: pickName(selected.name), n: fmt(r.balance ?? w?.balance ?? 0) }));
      setSelected(null);
    } catch (err) {
      // A definite answer ends the intent; a lost one keeps the key for the retry.
      if (outcomeOf(err) === "final") retireKey(memoryKeyStore, scope);
      setMessage(errorText(err));
    } finally {
      busy.current = false;
    }
  };

  const claimNow = () =>
    claim.mutate(undefined, {
      onSuccess: (g) => setMessage(g.granted > 0 ? t("live.granted", { n: fmt(g.granted) }) : t("live.alreadyClaimed")),
      onError: () => setMessage(t("common.error")),
    });

  return (
    <Modal visible={open} transparent animationType="slide" onRequestClose={onClose} statusBarTranslucent>
      <Pressable style={styles.scrim} onPress={onClose} accessibilityLabel={t("common.close")} />
      <View style={[styles.sheet, { paddingBottom: insets.bottom + space.md }]}>
        <View style={styles.header}>
          <Text style={styles.title}>{t("live.gifts")}</Text>
          <View style={styles.balance}>
            <Ionicons name="logo-bitcoin" size={14} color="#facc15" />
            <Text style={styles.balanceText}>{w ? fmt(w.balance) : "…"}</Text>
          </View>
          <Pressable onPress={onClose} hitSlop={10} accessibilityLabel={t("common.close")}>
            <Ionicons name="close" size={22} color={colors.text} />
          </Pressable>
        </View>

        {host ? (
          <Text style={styles.note}>{t("live.hostSelf")}</Text>
        ) : !broadcast.gifts_enabled ? (
          <Text style={styles.note}>{t("live.giftsOff")}</Text>
        ) : (
          <>
            {w && !w.claimed_today && w.balance < w.cap ? (
              <Pressable style={styles.claim} onPress={claimNow} disabled={claim.isPending} accessibilityRole="button">
                <Ionicons name="sparkles" size={14} color="#fff" />
                <Text style={styles.claimText}>{t("live.claimDaily", { n: fmt(w.daily_grant) })}</Text>
              </Pressable>
            ) : null}
            {gifts.isPending ? <ActivityIndicator color={colors.accent} style={{ marginVertical: space.xl }} /> : null}
            <FlatList
              data={gifts.data?.items ?? []}
              keyExtractor={(g) => g.id}
              numColumns={4}
              style={styles.grid}
              renderItem={({ item }) => {
                const on = selected?.id === item.id;
                const freeLeft = free(item);
                return (
                  <Pressable
                    style={[styles.tile, on && styles.tileOn]}
                    onPress={() => {
                      setSelected(on ? null : item);
                      setQty(1);
                      setMessage(null);
                    }}
                    accessibilityRole="button"
                    accessibilityState={{ selected: on }}
                    accessibilityLabel={`${pickName(item.name)}, ${freeLeft > 0 ? t("live.free") : t("live.price", { n: fmt(item.price) })}`}
                  >
                    <View style={styles.thumb}>
                      <GiftThumb effect={effects.data?.[refKey(item.effect)]} />
                    </View>
                    <Text style={styles.tileName} numberOfLines={1}>
                      {pickName(item.name)}
                    </Text>
                    <Text style={[styles.tilePrice, freeLeft > 0 && styles.freeText]}>{freeLeft > 0 ? t("live.free") : fmt(item.price)}</Text>
                  </Pressable>
                );
              }}
            />
            {selected ? (
              <View style={styles.actions}>
                {!useFree
                  ? GIFT_QUANTITIES.map((q) => (
                      <Pressable
                        key={q}
                        onPress={() => setQty(q)}
                        style={[styles.qty, qty === q && styles.qtyOn]}
                        accessibilityRole="radio"
                        accessibilityState={{ selected: qty === q }}
                      >
                        <Text style={styles.qtyText}>{q}×</Text>
                      </Pressable>
                    ))
                  : null}
                <Pressable
                  style={[styles.send, (short || send.isPending) && styles.sendOff]}
                  onPress={() => void doSend()}
                  disabled={short || send.isPending}
                  accessibilityRole="button"
                >
                  {send.isPending ? (
                    <ActivityIndicator color="#fff" />
                  ) : (
                    <Text style={styles.sendText}>{useFree ? t("live.sendFree") : t("live.sendGift", { qty, n: fmt(total) })}</Text>
                  )}
                </Pressable>
              </View>
            ) : null}
            {message ? (
              <Text style={styles.message} accessibilityLiveRegion="polite">
                {message}
              </Text>
            ) : null}
            <Text style={styles.web}>{short ? t("live.insufficient") : t("live.topupOnWeb")}</Text>
          </>
        )}
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  scrim: { flex: 1, backgroundColor: "rgba(0,0,0,0.45)" },
  sheet: { backgroundColor: "#15161d", borderTopLeftRadius: radius.lg, borderTopRightRadius: radius.lg, padding: space.md, gap: space.sm, maxHeight: "70%" },
  header: { flexDirection: "row", alignItems: "center", gap: space.sm },
  title: { color: "#fff", fontFamily: fonts.bodyBold, fontSize: 15, flex: 1 },
  balance: { flexDirection: "row", alignItems: "center", gap: 4, backgroundColor: "rgba(255,255,255,0.1)", borderRadius: 999, paddingHorizontal: 8, paddingVertical: 2 },
  balanceText: { color: "#fff", fontFamily: fonts.bodyBold, fontSize: 13 },
  note: { color: "rgba(255,255,255,0.7)", fontFamily: fonts.body, paddingVertical: space.lg },
  claim: { flexDirection: "row", alignItems: "center", gap: 6, backgroundColor: "#f43f5e", borderRadius: 999, paddingHorizontal: 12, paddingVertical: 6, alignSelf: "flex-start" },
  claimText: { color: "#fff", fontFamily: fonts.bodyBold, fontSize: 12 },
  grid: { flexGrow: 0 },
  tile: { flex: 1 / 4, alignItems: "center", paddingVertical: space.sm, borderRadius: radius.md, borderWidth: 1, borderColor: "transparent", gap: 2 },
  tileOn: { borderColor: "#f43f5e", backgroundColor: "rgba(244,63,94,0.12)" },
  thumb: { width: 56, height: 56, alignItems: "center", justifyContent: "center", overflow: "hidden" },
  thumbImg: { width: 52, height: 52 },
  tileName: { color: "#fff", fontFamily: fonts.bodyMedium, fontSize: 11, maxWidth: "90%" },
  tilePrice: { color: "rgba(255,255,255,0.6)", fontFamily: fonts.body, fontSize: 11 },
  freeText: { color: "#4ade80" },
  actions: { flexDirection: "row", alignItems: "center", gap: space.sm },
  qty: { borderRadius: 999, borderWidth: 1, borderColor: "rgba(255,255,255,0.2)", paddingHorizontal: 12, paddingVertical: 6 },
  qtyOn: { borderColor: "#f43f5e", backgroundColor: "rgba(244,63,94,0.2)" },
  qtyText: { color: "#fff", fontFamily: fonts.bodyBold, fontSize: 13 },
  send: { flex: 1, backgroundColor: "#f43f5e", borderRadius: 999, paddingVertical: 10, alignItems: "center" },
  sendOff: { opacity: 0.5 },
  sendText: { color: "#fff", fontFamily: fonts.bodyBold, fontSize: 14 },
  message: { color: "#fff", fontFamily: fonts.body, fontSize: 13 },
  web: { color: "rgba(255,255,255,0.55)", fontFamily: fonts.body, fontSize: 12 },
});
