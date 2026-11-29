"use client";

import { GlintFeed } from "@/components/glints/glint-feed";
import { useProfileCard } from "@/components/profile/user-profile-card";
import { useShellUser } from "@/hooks/use-shell-user";
import { useT } from "@/i18n/provider";

/** The signed-in user's own Glints with a PERSONAL composer; the card menu offers profile pins. */
export function OwnGlints() {
  const t = useT();
  const me = useShellUser();
  return (
    <GlintFeed
      surface={me ? "me/glints" : null}
      empty={{ title: t("glints.empty.own"), body: t("glints.empty.ownBody") }}
      composer={{ origin: "PERSONAL" }}
    />
  );
}

/**
 * Glints on someone's public profile. Publishing filters by audience,
 * follows and blocks; the page only shows what came back.
 */
export function UserGlints({ handle }: { handle: string }) {
  const t = useT();
  const me = useShellUser();
  const q = useProfileCard(handle);
  const id = q.data?.id ?? null;
  if (!id) return null;
  const own = me?.id === id;
  return (
    <section aria-labelledby="profile-glints" className="space-y-3">
      <h2 id="profile-glints" className="font-display text-lg font-semibold text-glitch-text">
        {t("glints.tabs.glints")}
      </h2>
      <GlintFeed
        surface={`users/${id}/glints`}
        empty={own ? { title: t("glints.empty.own"), body: t("glints.empty.ownBody") } : { title: t("glints.empty.profile"), body: t("glints.empty.profileBody") }}
        composer={own ? { origin: "PERSONAL" } : undefined}
      />
    </section>
  );
}
