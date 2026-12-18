/**
 * Onboarding for a new account (same rules as the web wizard): a display
 * name and handle, an avatar (a DiceBear critter or a photo), optional
 * interests, then Identity marks onboarding complete. If it was already
 * completed on the web, the screen lets the user straight in.
 */
import { useQuery } from "@tanstack/react-query";
import { Image } from "expo-image";
import * as ImagePicker from "expo-image-picker";
import { useEffect, useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, Text, View } from "react-native";
import { SvgXml } from "react-native-svg";
import { Avatar } from "@/components/avatar";
import { Field, FormError, FormLink, FormScreen } from "@/components/form";
import { Button, Muted, Title } from "@/components/ui";
import { t } from "@/i18n";
import { account, accountErrorKey, uploadAvatar } from "@/lib/account";
import { ApiError, signOut } from "@/lib/api";
import { DICEBEAR_SEEDS, DICEBEAR_STYLE, dicebearSvg } from "@/lib/dicebear";
import { queryClient } from "@/lib/query";
import { markOnboarded } from "@/lib/session";
import { handleOk } from "@/lib/validate";
import { colors, fonts, radius, space } from "@/theme";

type Step = "identity" | "avatar" | "interests";

export default function Onboarding() {
  const me = useQuery({ queryKey: ["me"], queryFn: account.me });
  const topics = useQuery({ queryKey: ["topics"], queryFn: account.topics, staleTime: 60 * 60_000 });
  const [step, setStep] = useState<Step>("identity");
  const [displayName, setDisplayName] = useState<string | null>(null);
  const [handle, setHandle] = useState<string | null>(null);
  const [seed, setSeed] = useState<string | null>(null);
  const [photo, setPhoto] = useState<string | null>(null);
  const [picked, setPicked] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const done = me.data?.onboarding_completed_at;
  useEffect(() => {
    if (done) void markOnboarded(me.data?.handle);
  }, [done, me.data?.handle]);

  const name = displayName ?? me.data?.display_name ?? "";
  const h = handle ?? me.data?.handle ?? "";
  const fail = (err: unknown) => setError(t(accountErrorKey(err instanceof ApiError ? err.code : undefined)));

  const saveIdentity = async () => {
    setError(null);
    if (!name.trim()) return setError(t("account.errors.displayName"));
    if (!handleOk(h)) return setError(t("account.errors.handle"));
    setBusy(true);
    try {
      if (h.trim().toLowerCase() !== me.data?.handle.toLowerCase()) {
        const a = await account.handleAvailable(h.trim());
        if (!a.available) {
          setBusy(false);
          return setError(t("account.errors.handle_taken"));
        }
      }
      await account.patchMe({ display_name: name.trim(), handle: h.trim() });
      setStep("avatar");
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const pickPhoto = async () => {
    const r = await ImagePicker.launchImageLibraryAsync({ mediaTypes: ["images"], allowsEditing: true, aspect: [1, 1], quality: 0.85 });
    if (r.canceled || !r.assets[0]) return;
    const a = r.assets[0];
    setBusy(true);
    setError(null);
    try {
      const type = a.mimeType === "image/png" || a.mimeType === "image/webp" ? a.mimeType : "image/jpeg";
      const size = a.fileSize ?? (await (await fetch(a.uri)).blob()).size;
      await uploadAvatar({ uri: a.uri, type, size });
      setPhoto(a.uri);
      setSeed(null);
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const saveAvatar = async () => {
    setError(null);
    const chosen = seed ?? (photo ? null : me.data?.avatar_kind === "DICEBEAR" ? me.data.avatar_seed : DICEBEAR_SEEDS[0]);
    setBusy(true);
    try {
      if (chosen && !photo) await account.avatarDicebear(DICEBEAR_STYLE, chosen);
      setStep("interests");
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const finish = async () => {
    setError(null);
    setBusy(true);
    try {
      if (picked.length) await account.putInterests(picked);
      const p = await account.completeOnboarding();
      queryClient.removeQueries({ queryKey: ["me"] });
      await markOnboarded(p.handle);
    } catch (err) {
      fail(err);
      setBusy(false);
    }
  };

  if (me.isPending || done) {
    return (
      <View style={[styles.flex, styles.center]}>
        <ActivityIndicator color={colors.accent} />
      </View>
    );
  }

  return (
    <FormScreen>
      <Text style={styles.steps}>
        {t("onboarding.step", { n: step === "identity" ? 1 : step === "avatar" ? 2 : 3, total: 3 })}
      </Text>
      {step === "identity" ? (
        <>
          <Title>{t("onboarding.identityTitle")}</Title>
          <Muted>{t("onboarding.identityHint")}</Muted>
          <Field label={t("profile.displayName")} value={name} onChangeText={setDisplayName} maxLength={64} />
          <Field
            label={t("profile.handle")}
            value={h}
            onChangeText={setHandle}
            autoCapitalize="none"
            autoCorrect={false}
            maxLength={32}
            hint={t("onboarding.handleHint")}
          />
          <FormError text={error} />
          <Button label={t("onboarding.next")} onPress={() => void saveIdentity()} disabled={busy} />
        </>
      ) : step === "avatar" ? (
        <>
          <Title>{t("onboarding.avatarTitle")}</Title>
          <View style={styles.preview}>
            {photo ? (
              <Image source={{ uri: photo }} style={styles.photo} />
            ) : (
              <Avatar name={name} seed={seed ?? (me.data?.avatar_kind === "DICEBEAR" ? me.data.avatar_seed : DICEBEAR_SEEDS[0])} size={96} />
            )}
            {photo ? <Muted>{t("onboarding.photoSet")}</Muted> : null}
          </View>
          <View style={styles.grid}>
            {DICEBEAR_SEEDS.map((s) => (
              <Pressable
                key={s}
                onPress={() => {
                  setSeed(s);
                  setPhoto(null);
                }}
                style={[styles.seed, seed === s && styles.seedOn]}
                accessibilityRole="button"
                accessibilityLabel={s}
                accessibilityState={{ selected: seed === s }}
              >
                <SvgXml xml={dicebearSvg(s)} width={56} height={56} />
              </Pressable>
            ))}
          </View>
          <Button label={t("onboarding.uploadPhoto")} variant="secondary" onPress={() => void pickPhoto()} disabled={busy} />
          <FormError text={error} />
          <Button label={t("onboarding.next")} onPress={() => void saveAvatar()} disabled={busy} />
        </>
      ) : (
        <>
          <Title>{t("onboarding.interestsTitle")}</Title>
          <Muted>{t("onboarding.interestsHint")}</Muted>
          <View style={styles.chips}>
            {(topics.data?.topics ?? []).map((tp) => {
              const on = picked.includes(tp.key);
              return (
                <Pressable
                  key={tp.key}
                  onPress={() => setPicked((cur) => (on ? cur.filter((k) => k !== tp.key) : [...cur, tp.key]))}
                  style={[styles.chip, on && styles.chipOn]}
                  accessibilityRole="checkbox"
                  accessibilityState={{ checked: on }}
                >
                  <Text style={styles.chipText}>{tp.label}</Text>
                </Pressable>
              );
            })}
          </View>
          <FormError text={error} />
          <Button
            label={t("onboarding.finish")}
            onPress={() => void finish()}
            disabled={busy}
            icon={busy ? <ActivityIndicator color={colors.bg} /> : undefined}
          />
        </>
      )}
      <FormLink label={t("profile.signOut")} onPress={() => void signOut()} />
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  center: { alignItems: "center", justifyContent: "center" },
  steps: { color: colors.accent, fontFamily: fonts.bodyBold, fontSize: 12, letterSpacing: 1 },
  photo: { width: 96, height: 96, borderRadius: 48 },
  preview: { alignItems: "center", gap: space.sm, marginVertical: space.md },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: space.sm, justifyContent: "center" },
  seed: { borderRadius: radius.md, borderWidth: 2, borderColor: "transparent", padding: 2, backgroundColor: colors.surface },
  seedOn: { borderColor: colors.accent },
  chips: { flexDirection: "row", flexWrap: "wrap", gap: space.sm, marginTop: space.sm },
  chip: { borderRadius: radius.pill, borderWidth: 1, borderColor: colors.border, paddingHorizontal: space.md, paddingVertical: 8 },
  chipOn: { borderColor: colors.accent, backgroundColor: colors.surface2 },
  chipText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 14 },
});
