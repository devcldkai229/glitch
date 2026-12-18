/** Edit profile: display name, handle, bio and avatar (critter or photo). */
import { useQuery } from "@tanstack/react-query";
import { Image } from "expo-image";
import * as ImagePicker from "expo-image-picker";
import { router, Stack } from "expo-router";
import { useState } from "react";
import { ActivityIndicator, Pressable, StyleSheet, View } from "react-native";
import { SvgXml } from "react-native-svg";
import { Avatar } from "@/components/avatar";
import { Field, FormError, FormScreen } from "@/components/form";
import { Button, ErrorRetry, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { account, accountErrorKey, uploadAvatar } from "@/lib/account";
import { ApiError } from "@/lib/api";
import { DICEBEAR_SEEDS, DICEBEAR_STYLE, dicebearSvg } from "@/lib/dicebear";
import { qk, queryClient } from "@/lib/query";
import { currentSession, saveSession } from "@/lib/session";
import { handleOk } from "@/lib/validate";
import { colors, radius, space } from "@/theme";

export default function EditProfile() {
  const me = useQuery({ queryKey: ["me"], queryFn: account.me });
  const [name, setName] = useState<string | null>(null);
  const [handle, setHandle] = useState<string | null>(null);
  const [bio, setBio] = useState<string | null>(null);
  const [photo, setPhoto] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const fail = (err: unknown) => setError(t(accountErrorKey(err instanceof ApiError ? err.code : undefined)));

  const refreshShell = () => {
    void queryClient.invalidateQueries({ queryKey: qk.shell });
    void queryClient.invalidateQueries({ queryKey: ["me"] });
  };

  const setSeed = async (seed: string) => {
    setBusy(true);
    setError(null);
    try {
      await account.avatarDicebear(DICEBEAR_STYLE, seed);
      setPhoto(null);
      refreshShell();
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
      refreshShell();
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  const save = async () => {
    const p = me.data;
    if (!p) return;
    setError(null);
    const n = (name ?? p.display_name).trim();
    const h = (handle ?? p.handle).trim();
    const b = (bio ?? p.bio ?? "").trim();
    if (!n) return setError(t("account.errors.displayName"));
    if (!handleOk(h)) return setError(t("account.errors.handle"));
    setBusy(true);
    try {
      const patch: { display_name?: string; handle?: string; bio?: string } = {};
      if (n !== p.display_name) patch.display_name = n;
      if (h.toLowerCase() !== p.handle.toLowerCase()) patch.handle = h;
      if (b !== (p.bio ?? "")) patch.bio = b;
      if (Object.keys(patch).length) {
        const updated = await account.patchMe(patch);
        const s = currentSession();
        if (s && updated.handle !== s.user.handle) await saveSession({ ...s, user: { ...s.user, handle: updated.handle } });
        refreshShell();
      }
      router.back();
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  };

  if (me.isPending) return <Loading />;
  if (me.isError) return <ErrorRetry onRetry={() => void me.refetch()} />;
  const p = me.data;
  const seed = p.avatar_kind === "DICEBEAR" ? p.avatar_seed : null;

  return (
    <FormScreen top={false}>
      <Stack.Screen options={{ title: t("profile.edit") }} />
      <View style={styles.preview}>
        {photo ? (
          <Image source={{ uri: photo }} style={styles.photo} />
        ) : (
          <Avatar
            name={p.display_name}
            seed={seed ?? (p.avatar_kind === "OBJECT" ? `/api/avatar/${p.id}?v=${encodeURIComponent(p.avatar_object_key?.split("/").pop() ?? "")}` : null)}
            size={96}
          />
        )}
        {busy ? <ActivityIndicator color={colors.accent} /> : null}
      </View>
      <View style={styles.grid}>
        {DICEBEAR_SEEDS.map((s) => (
          <Pressable
            key={s}
            onPress={() => void setSeed(s)}
            disabled={busy}
            style={[styles.seed, seed === s && !photo && styles.seedOn]}
            accessibilityRole="button"
            accessibilityLabel={s}
          >
            <SvgXml xml={dicebearSvg(s)} width={44} height={44} />
          </Pressable>
        ))}
      </View>
      <Button label={t("onboarding.uploadPhoto")} variant="secondary" onPress={() => void pickPhoto()} disabled={busy} />
      <Field label={t("profile.displayName")} defaultValue={p.display_name} onChangeText={setName} maxLength={64} />
      <Field
        label={t("profile.handle")}
        defaultValue={p.handle}
        onChangeText={setHandle}
        autoCapitalize="none"
        autoCorrect={false}
        maxLength={32}
        hint={t("onboarding.handleHint")}
      />
      <Field label={t("profile.bio")} defaultValue={p.bio ?? ""} onChangeText={setBio} multiline maxLength={300} />
      <Muted>{t("profile.bioHint")}</Muted>
      <FormError text={error} />
      <Button label={t("chat.save")} onPress={() => void save()} disabled={busy} />
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  preview: { alignItems: "center", gap: space.sm, marginVertical: space.md },
  photo: { width: 96, height: 96, borderRadius: 48 },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: space.sm, justifyContent: "center", marginBottom: space.sm },
  seed: { borderRadius: radius.md, borderWidth: 2, borderColor: "transparent", padding: 2, backgroundColor: colors.surface },
  seedOn: { borderColor: colors.accent },
});
