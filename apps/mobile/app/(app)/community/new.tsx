/**
 * Create a community: name, address (slug, filled from the name until the
 * user edits it, checked against Community as they type), description,
 * visibility and join policy. Community creates #general and #announcements.
 */
import { isValidCommunitySlug, slugFromName } from "@glitch/client/community/slug";
import type { CommunityVisibility, JoinPolicy } from "@glitch/client/community/types";
import { router, Stack } from "expo-router";
import { useEffect, useState } from "react";
import { StyleSheet, Text } from "react-native";
import { Field, FormError, FormScreen } from "@/components/form";
import { Choice } from "@/components/choice";
import { Button } from "@/components/ui";
import { t } from "@/i18n";
import { admin, adminErrorKey } from "@/lib/admin";
import { ApiError } from "@/lib/api";
import { qk, queryClient } from "@/lib/query";
import { colors, fonts, space } from "@/theme";

type SlugState = "idle" | "checking" | "free" | "taken" | "invalid";

/** "Hội Cú Đêm" → "Hoi Cu Dem", so Vietnamese names give a readable slug. */
const unaccent = (s: string) => s.normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/đ/g, "d").replace(/Đ/g, "D");

/** While typing: same rules as the shared normalizer, but a trailing dash stays. */
const typingSlug = (raw: string) =>
  unaccent(raw)
    .toLowerCase()
    .replace(/[\s_]+/g, "-")
    .replace(/[^a-z0-9-]/g, "")
    .replace(/-+/g, "-")
    .replace(/^-/, "")
    .slice(0, 48);

export default function NewCommunity() {
  const [name, setName] = useState("");
  const [slug, setSlug] = useState("");
  const [slugEdited, setSlugEdited] = useState(false);
  const [description, setDescription] = useState("");
  const [visibility, setVisibility] = useState<CommunityVisibility>("PUBLIC");
  const [policy, setPolicy] = useState<JoinPolicy>("OPEN");
  /** Last answer from Community for a slug. */
  const [checked, setChecked] = useState<{ slug: string; available: boolean } | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const effectiveSlug = slugEdited ? slug : slugFromName(unaccent(name));

  useEffect(() => {
    const s = effectiveSlug;
    if (!isValidCommunitySlug(s)) return;
    let live = true;
    const h = setTimeout(() => {
      admin
        .slugAvailable(s)
        .then((r) => live && setChecked({ slug: s, available: r.available }))
        .catch(() => undefined);
    }, 400);
    return () => {
      live = false;
      clearTimeout(h);
    };
  }, [effectiveSlug]);

  const slugState: SlugState = !effectiveSlug
    ? "idle"
    : !isValidCommunitySlug(effectiveSlug)
      ? "invalid"
      : checked?.slug === effectiveSlug
        ? checked.available
          ? "free"
          : "taken"
        : "checking";

  const canSubmit = name.trim().length >= 2 && isValidCommunitySlug(effectiveSlug) && slugState !== "taken" && !busy;

  const submit = async () => {
    if (!canSubmit) return;
    setBusy(true);
    setError(null);
    try {
      const c = await admin.create({
        name: name.trim(),
        slug: effectiveSlug,
        description: description.trim() || null,
        visibility,
        join_policy: policy,
      });
      await queryClient.invalidateQueries({ queryKey: qk.shell });
      router.replace({ pathname: "/community/[id]", params: { id: c.id, name: c.name } });
    } catch (err) {
      setError(t(adminErrorKey(err instanceof ApiError ? err.code : undefined)));
      if (err instanceof ApiError && err.code === "SLUG_TAKEN") setChecked({ slug: effectiveSlug, available: false });
    } finally {
      setBusy(false);
    }
  };

  const slugHint =
    slugState === "checking"
      ? t("create.slugChecking")
      : slugState === "free"
        ? t("create.slugFree")
        : slugState === "taken"
          ? t("create.slugTaken")
          : slugState === "invalid"
            ? t("create.slugInvalid")
            : t("create.slugHint");

  return (
    <FormScreen top={false}>
      <Stack.Screen options={{ title: t("create.title") }} />
      <Field label={t("create.name")} value={name} onChangeText={setName} maxLength={100} autoFocus placeholder={t("create.namePlaceholder")} />
      <Field
        label={t("create.slug")}
        value={effectiveSlug}
        onChangeText={(v) => {
          setSlugEdited(true);
          setSlug(typingSlug(v));
        }}
        autoCapitalize="none"
        autoCorrect={false}
        maxLength={48}
        hint={slugHint}
      />
      <Field
        label={t("create.description")}
        value={description}
        onChangeText={setDescription}
        multiline
        maxLength={1000}
        placeholder={t("create.descriptionPlaceholder")}
      />
      <Text style={styles.label}>{t("create.visibility")}</Text>
      <Choice
        value={visibility}
        onChange={setVisibility}
        options={[
          { value: "PUBLIC", label: t("create.public"), hint: t("create.publicHint") },
          { value: "PRIVATE", label: t("create.private"), hint: t("create.privateHint") },
        ]}
      />
      <Text style={styles.label}>{t("create.joinPolicy")}</Text>
      <Choice
        value={policy}
        onChange={setPolicy}
        options={[
          { value: "OPEN", label: t("create.open"), hint: t("create.openHint") },
          { value: "APPROVAL", label: t("create.approval"), hint: t("create.approvalHint") },
          { value: "INVITE_ONLY", label: t("create.inviteOnly"), hint: t("create.inviteOnlyHint") },
        ]}
      />
      <FormError text={error} />
      <Button label={busy ? t("common.loading") : t("create.submit")} onPress={() => void submit()} disabled={!canSubmit} />
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: space.md },
});
