/** Admin → General: icon, banner, topics, name, description, visibility and join policy (MANAGE_COMMUNITY). */
import type { CommunityVisibility, JoinPolicy } from "@glitch/client/community/types";
import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { StyleSheet, Text } from "react-native";
import { Choice } from "@/components/choice";
import { Field, FormScreen } from "@/components/form";
import { Button, ErrorRetry, Loading } from "@/components/ui";
import { t } from "@/i18n";
import { admin, adminKeys } from "@/lib/admin";
import { qk } from "@/lib/query";
import { colors, fonts, space } from "@/theme";
import { AppearanceSection } from "./appearance";
import { run } from "./common";

export function GeneralTab({ communityId }: { communityId: string }) {
  const header = useQuery({ queryKey: adminKeys.header(communityId), queryFn: () => admin.header(communityId) });
  const [name, setName] = useState<string | null>(null);
  const [description, setDescription] = useState<string | null>(null);
  const [visibility, setVisibility] = useState<CommunityVisibility | null>(null);
  const [policy, setPolicy] = useState<JoinPolicy | null>(null);
  const [busy, setBusy] = useState(false);

  if (header.isPending) return <Loading />;
  if (header.isError) return <ErrorRetry onRetry={() => void header.refetch()} />;
  const h = header.data;
  const n = name ?? h.name;
  const d = description ?? h.description ?? "";
  const v = visibility ?? (h.visibility as CommunityVisibility);
  const p = policy ?? (h.join_policy as JoinPolicy);
  const dirty = n.trim() !== h.name || d.trim() !== (h.description ?? "") || v !== h.visibility || p !== h.join_policy;

  const save = async () => {
    setBusy(true);
    const ok = await run(
      () =>
        admin.patch(communityId, {
          version: h.version,
          ...(n.trim() !== h.name ? { name: n.trim() } : {}),
          ...(d.trim() !== (h.description ?? "") ? { description: d.trim() || null } : {}),
          ...(v !== h.visibility ? { visibility: v } : {}),
          ...(p !== h.join_policy ? { join_policy: p } : {}),
        }),
      [adminKeys.header(communityId), qk.shell, qk.workspace(communityId)],
      t("admin.saved"),
    );
    setBusy(false);
    if (ok) {
      setName(null);
      setDescription(null);
      setVisibility(null);
      setPolicy(null);
    }
  };

  return (
    <FormScreen top={false}>
      <AppearanceSection header={h} />
      <Field label={t("create.name")} value={n} onChangeText={setName} maxLength={100} />
      <Field label={t("create.description")} value={d} onChangeText={setDescription} multiline maxLength={1000} />
      <Text style={styles.label}>{t("create.visibility")}</Text>
      <Choice
        value={v}
        onChange={setVisibility}
        options={[
          { value: "PUBLIC", label: t("create.public"), hint: t("create.publicHint") },
          { value: "PRIVATE", label: t("create.private"), hint: t("create.privateHint") },
        ]}
      />
      <Text style={styles.label}>{t("create.joinPolicy")}</Text>
      <Choice
        value={p}
        onChange={setPolicy}
        options={[
          { value: "OPEN", label: t("create.open"), hint: t("create.openHint") },
          { value: "APPROVAL", label: t("create.approval"), hint: t("create.approvalHint") },
          { value: "INVITE_ONLY", label: t("create.inviteOnly"), hint: t("create.inviteOnlyHint") },
        ]}
      />
      <Text style={styles.hint}>{t("admin.address", { slug: h.slug })}</Text>
      <Button label={busy ? t("common.loading") : t("admin.save")} onPress={() => void save()} disabled={!dirty || busy || n.trim().length < 2} />
    </FormScreen>
  );
}

const styles = StyleSheet.create({
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: space.md },
  hint: { color: colors.muted, fontFamily: fonts.body, fontSize: 12, marginVertical: space.sm },
});
