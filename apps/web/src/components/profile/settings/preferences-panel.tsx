"use client";

import { SAFETY_FILTER_LABELS } from "@/data/profile/fixtures";
import { ToggleRow } from "@/components/profile/settings/toggle-row";
import { Label } from "@/components/ui/label";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function PreferencesPanel() {
  const prefs = useProfileDemoStore((s) => s.draft.preferences);
  const setPreferencesDraft = useProfileDemoStore((s) => s.setPreferencesDraft);

  return (
    <div className="space-y-8">
      <section>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Communication
        </h2>
        <ToggleRow
          id="allow_dm"
          label="Allow direct messages"
          description="People you are not blocked from can send you DMs when Messaging supports it."
          checked={prefs.allow_dm}
          onChange={(allow_dm) => setPreferencesDraft({ allow_dm })}
        />
        <ToggleRow
          id="allow_mentions"
          label="Allow mentions"
          description="Others can mention your handle in conversations you can access."
          checked={prefs.allow_mentions}
          onChange={(allow_mentions) => setPreferencesDraft({ allow_mentions })}
        />
      </section>

      <section>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Discovery
        </h2>
        <ToggleRow
          id="allow_discovery"
          label="Appear in discovery"
          description="Let GLITCH suggest you in discovery surfaces when they ship."
          checked={prefs.allow_discovery}
          onChange={(allow_discovery) => setPreferencesDraft({ allow_discovery })}
        />
      </section>

      <section>
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Data &amp; AI
        </h2>
        <p className="mb-2 text-xs text-glitch-muted">
          Each consent is independent — enabling one never turns on another.
        </p>
        <ToggleRow
          id="allow_behavior_tracking"
          label="Behavior tracking"
          description="Optional analytics that improve product quality. Off by default."
          checked={prefs.allow_behavior_tracking}
          onChange={(allow_behavior_tracking) =>
            setPreferencesDraft({ allow_behavior_tracking })
          }
        />
        <ToggleRow
          id="allow_ai_features"
          label="AI features"
          description="Allow AI-assisted features when available in your communities."
          checked={prefs.allow_ai_features}
          onChange={(allow_ai_features) =>
            setPreferencesDraft({ allow_ai_features })
          }
        />
        <ToggleRow
          id="allow_model_training"
          label="Model training"
          description="Allow anonymized signals for model improvement. Off by default and independent of AI features."
          checked={prefs.allow_model_training}
          onChange={(allow_model_training) =>
            setPreferencesDraft({ allow_model_training })
          }
        />
      </section>

      <section className="space-y-3">
        <h2 className="font-display text-base font-semibold text-glitch-text">
          Content safety
        </h2>
        <Label htmlFor="safety_filter_level">Safety filter level</Label>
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
              {level} — {SAFETY_FILTER_LABELS[level]}
            </option>
          ))}
        </select>
      </section>
    </div>
  );
}
