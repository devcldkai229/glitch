"use client";

import { ToggleRow } from "@/components/profile/settings/toggle-row";
import { Label } from "@/components/ui/label";
import type { DigestFrequency } from "@/data/profile/types";
import { useProfileDemoStore } from "@/stores/profile-demo-store";

const DIGESTS: { value: DigestFrequency; label: string }[] = [
  { value: "OFF", label: "Off" },
  { value: "INSTANT", label: "Instant" },
  { value: "DAILY", label: "Daily" },
  { value: "WEEKLY", label: "Weekly" },
];

export function NotificationsPanel() {
  const prefs = useProfileDemoStore((s) => s.draft.preferences);
  const setPreferencesDraft = useProfileDemoStore((s) => s.setPreferencesDraft);

  return (
    <div className="space-y-6">
      <p className="text-sm text-glitch-muted">
        Local preferences only — this preview does not request browser push
        permission or send email.
      </p>
      <ToggleRow
        id="notify_push"
        label="Push notifications"
        description="Alerts on this device when push delivery is available."
        checked={prefs.notify_push}
        onChange={(notify_push) => setPreferencesDraft({ notify_push })}
      />
      <ToggleRow
        id="notify_email"
        label="Email notifications"
        description="Occasional email updates for important activity."
        checked={prefs.notify_email}
        onChange={(notify_email) => setPreferencesDraft({ notify_email })}
      />
      <div className="space-y-2 pt-2">
        <Label htmlFor="digest_frequency">Digest frequency</Label>
        <select
          id="digest_frequency"
          className="h-8 w-full max-w-xs rounded-lg border border-input bg-glitch-bg px-2 text-sm text-glitch-text"
          value={prefs.digest_frequency}
          onChange={(e) =>
            setPreferencesDraft({
              digest_frequency: e.target.value as DigestFrequency,
            })
          }
        >
          {DIGESTS.map((d) => (
            <option key={d.value} value={d.value}>
              {d.label}
            </option>
          ))}
        </select>
      </div>
    </div>
  );
}
