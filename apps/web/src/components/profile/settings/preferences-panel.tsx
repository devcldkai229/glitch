"use client";

import { ToggleRow } from "@/components/profile/settings/toggle-row";
import { Label } from "@/components/ui/label";
import { useT } from "@/i18n/provider";
import { SAFETY_FILTER_KEYS } from "@/lib/profile/options";
import { useProfileStore } from "@/stores/profile-store";

export function PreferencesPanel() {
  const prefs = useProfileStore((s) => s.draft.preferences);
  const setPreferencesDraft = useProfileStore((s) => s.setPreferencesDraft);
  const t = useT();

  return (
    <div className="space-y-8">
      <section>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          {t("profileSettings.privacy.communication")}
        </h2>
        <ToggleRow
          id="allow_dm"
          label={t("profileSettings.privacy.allowDm")}
          description={t("profileSettings.privacy.allowDmHint")}
          checked={prefs.allow_dm}
          onChange={(allow_dm) => setPreferencesDraft({ allow_dm })}
        />
        <ToggleRow
          id="allow_mentions"
          label={t("profileSettings.privacy.allowMentions")}
          description={t("profileSettings.privacy.allowMentionsHint")}
          checked={prefs.allow_mentions}
          onChange={(allow_mentions) => setPreferencesDraft({ allow_mentions })}
        />
      </section>

      <section>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          {t("profileSettings.privacy.discovery")}
        </h2>
        <ToggleRow
          id="allow_discovery"
          label={t("profileSettings.privacy.allowDiscovery")}
          description={t("profileSettings.privacy.allowDiscoveryHint")}
          checked={prefs.allow_discovery}
          onChange={(allow_discovery) => setPreferencesDraft({ allow_discovery })}
        />
      </section>

      <section>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          {t("profileSettings.privacy.dataAi")}
        </h2>
        <p className="mb-2 text-xs text-glitch-muted">
          {t("profileSettings.privacy.consentNote")}
        </p>
        <ToggleRow
          id="allow_behavior_tracking"
          label={t("profileSettings.privacy.tracking")}
          description={t("profileSettings.privacy.trackingHint")}
          checked={prefs.allow_behavior_tracking}
          onChange={(allow_behavior_tracking) =>
            setPreferencesDraft({ allow_behavior_tracking })
          }
        />
        <ToggleRow
          id="allow_ai_features"
          label={t("profileSettings.privacy.ai")}
          description={t("profileSettings.privacy.aiHint")}
          checked={prefs.allow_ai_features}
          onChange={(allow_ai_features) =>
            setPreferencesDraft({ allow_ai_features })
          }
        />
        <ToggleRow
          id="allow_model_training"
          label={t("profileSettings.privacy.training")}
          description={t("profileSettings.privacy.trainingHint")}
          checked={prefs.allow_model_training}
          onChange={(allow_model_training) =>
            setPreferencesDraft({ allow_model_training })
          }
        />
      </section>

      <section className="space-y-3">
        <h2 className="font-display text-base font-semibold text-glitch-text">
          {t("profileSettings.privacy.safety")}
        </h2>
        <Label htmlFor="safety_filter_level">{t("profileSettings.privacy.safetyLevel")}</Label>
        <select
          id="safety_filter_level"
          className="h-8 w-full max-w-xs rounded-lg border border-input bg-glitch-bg px-2 text-sm text-glitch-text"
          value={prefs.safety_filter_level}
          onChange={(e) =>
            setPreferencesDraft({
              safety_filter_level: Number(e.target.value) as 0 | 1 | 2 | 3,
            })
          }
        >
          {([0, 1, 2, 3] as const).map((level) => (
            <option key={level} value={level}>
              {t(SAFETY_FILTER_KEYS[level])}
            </option>
          ))}
        </select>
      </section>
    </div>
  );
}
