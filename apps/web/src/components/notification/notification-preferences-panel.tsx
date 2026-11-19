"use client";

import { COMMUNITY_WORLDS } from "@/data/community/fixtures";
import { notificationCommunityMeta } from "@/data/notification/fixtures";
import type {
  DigestMode,
  NotificationPreference,
} from "@/data/notification/types";
import { communityAccentClass } from "@/lib/home/community-accent";
import { resolveEffectivePreference } from "@/lib/notification/preference-resolve";
import { cn } from "@/lib/utils";
import { useNotificationPreviewStore } from "@/stores/notification-preview-store";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";

const JOINED_COMMUNITY_IDS = [
  "cw-signal-lab",
  "cw-pixel-forge",
  "cw-orbit-ai",
  "cw-type-atelier",
] as const;

const DIGESTS: { value: DigestMode; label: string }[] = [
  { value: "OFF", label: "Off" },
  { value: "INSTANT", label: "Instant (N3 preview)" },
  { value: "DAILY", label: "Daily digest (N3)" },
  { value: "WEEKLY", label: "Weekly digest (N3)" },
];

export function NotificationPreferencesPanel() {
  const preferences = useNotificationPreviewStore((s) => s.preferences);
  const selectedCommunityId = useNotificationPreviewStore(
    (s) => s.selectedCommunityId,
  );
  const setSelectedCommunityId = useNotificationPreviewStore(
    (s) => s.setSelectedCommunityId,
  );
  const upsertPreference = useNotificationPreviewStore(
    (s) => s.upsertPreference,
  );
  const removeOverride = useNotificationPreviewStore((s) => s.removeOverride);
  const lastNotice = useNotificationPreviewStore((s) => s.lastNotice);
  const resetFixtures = useNotificationPreviewStore((s) => s.resetFixtures);

  const global = preferences.find((p) => p.scopeType === "GLOBAL");
  const communityPref = preferences.find(
    (p) =>
      p.scopeType === "COMMUNITY" && p.communityId === selectedCommunityId,
  );
  const selectedWorld = COMMUNITY_WORLDS.find(
    (c) => c.id === selectedCommunityId,
  );
  const channelPrefs = preferences.filter(
    (p) =>
      p.scopeType === "CHANNEL" && p.communityId === selectedCommunityId,
  );

  const effective = resolveEffectivePreference(preferences, {
    communityId: selectedCommunityId,
    communityName: selectedWorld?.name,
  });

  return (
    <div className="space-y-8">
      <header className="space-y-1">
        <h2 className="font-display text-xl font-semibold text-glitch-text sm:text-2xl">
          Stay connected, on your terms.
        </h2>
        <p className="text-sm text-glitch-muted">
          Choose what reaches you and when. Notification-owned scopes — not
          Identity privacy prefs. Local preview only; no email or push is sent.
        </p>
      </header>

      <section className="space-y-3 rounded-xl border border-glitch-border/70 bg-glitch-surface/20 p-4">
        <h3 className="text-sm font-medium text-glitch-text">
          Effective notifications
        </h3>
        <p className="text-sm text-glitch-accent">{effective.label}</p>
        <dl className="grid gap-2 text-xs text-glitch-muted sm:grid-cols-2">
          <div>
            In-app:{" "}
            <span className="text-glitch-text">
              {effective.deliverInApp ? "On" : "Off"}
            </span>
          </div>
          <div>
            Email:{" "}
            <span className="text-glitch-text">
              {effective.deliverEmail ? "On" : "Off"}
            </span>
          </div>
          <div>
            Mentions only:{" "}
            <span className="text-glitch-text">
              {effective.mentionsOnly ? "Yes" : "No"}
            </span>
          </div>
          <div>
            Digest:{" "}
            <span className="text-glitch-text">{effective.digestMode}</span>
          </div>
        </dl>
      </section>

      <section className="space-y-4">
        <h3 className="font-display text-base font-semibold text-glitch-text">
          Global
        </h3>
        <Toggle
          id="global-in-app"
          label="In-app notifications"
          description="N1 durable inbox. Badge and center use this fixture store."
          checked={global?.deliverInApp ?? true}
          onChange={(deliverInApp) =>
            upsertPreference("GLOBAL", {}, { deliverInApp })
          }
        />
        <Toggle
          id="global-email"
          label="Email notifications"
          description="N3 capability preview — this UI does not send email."
          checked={global?.deliverEmail ?? false}
          onChange={(deliverEmail) =>
            upsertPreference("GLOBAL", {}, { deliverEmail })
          }
        />
        <Toggle
          id="global-mentions"
          label="Mentions only"
          description="Channel activity notifications limited to mentions (SYSTEM still created)."
          checked={global?.mentionsOnly ?? false}
          onChange={(mentionsOnly) =>
            upsertPreference("GLOBAL", {}, { mentionsOnly })
          }
        />
        <QuietHoursEditor
          value={global?.quietHours ?? null}
          onChange={(quietHours) =>
            upsertPreference("GLOBAL", {}, { quietHours })
          }
        />
        <div className="space-y-2">
          <Label htmlFor="digest_mode">Digest mode</Label>
          <select
            id="digest_mode"
            className="h-8 w-full max-w-xs rounded-lg border border-input bg-glitch-bg px-2 text-sm text-glitch-text"
            value={global?.digestMode ?? "OFF"}
            onChange={(e) =>
              upsertPreference("GLOBAL", {}, {
                digestMode: e.target.value as DigestMode,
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
      </section>

      <section className="space-y-4">
        <h3 className="font-display text-base font-semibold text-glitch-text">
          Communities
        </h3>
        <ul className="grid gap-2 sm:grid-cols-2">
          {JOINED_COMMUNITY_IDS.map((id) => {
            const meta = notificationCommunityMeta(id);
            const active = selectedCommunityId === id;
            const hasOverride = preferences.some(
              (p) => p.scopeType === "COMMUNITY" && p.communityId === id,
            );
            return (
              <li key={id}>
                <button
                  type="button"
                  onClick={() => setSelectedCommunityId(id)}
                  className={cn(
                    "flex w-full items-center gap-3 rounded-xl border px-3 py-2.5 text-left motion-safe:transition-colors",
                    active
                      ? "border-glitch-accent/40 bg-glitch-accent/10"
                      : "border-glitch-border/60 bg-glitch-surface/20 hover:bg-glitch-surface/40",
                  )}
                >
                  <span
                    className={cn(
                      "flex size-9 items-center justify-center rounded-full font-display text-xs font-semibold",
                      communityAccentClass(meta.accent),
                    )}
                  >
                    {meta.lettermark}
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm text-glitch-text">
                      {meta.name}
                    </span>
                    <span className="text-[11px] text-glitch-muted">
                      {hasOverride ? "Customized" : "Inherit global"}
                    </span>
                  </span>
                </button>
              </li>
            );
          })}
        </ul>

        {selectedCommunityId && selectedWorld ? (
          <div className="space-y-3 rounded-xl border border-glitch-border/60 bg-glitch-bg/40 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-sm font-medium text-glitch-text">
                {selectedWorld.name}
              </p>
              {communityPref ? (
                <Button
                  type="button"
                  size="sm"
                  variant="ghost"
                  className="h-7 text-[11px]"
                  onClick={() =>
                    removeOverride("COMMUNITY", {
                      communityId: selectedCommunityId,
                    })
                  }
                >
                  Remove override
                </Button>
              ) : (
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  className="h-7 text-[11px]"
                  onClick={() =>
                    upsertPreference(
                      "COMMUNITY",
                      { communityId: selectedCommunityId },
                      { mentionsOnly: true, deliverInApp: true },
                    )
                  }
                >
                  Customize this community
                </Button>
              )}
            </div>
            {communityPref ? (
              <>
                <Toggle
                  id="comm-mentions"
                  label="Mentions only"
                  description="Override for this community."
                  checked={communityPref.mentionsOnly}
                  onChange={(mentionsOnly) =>
                    upsertPreference(
                      "COMMUNITY",
                      { communityId: selectedCommunityId },
                      { mentionsOnly },
                    )
                  }
                />
                <Toggle
                  id="comm-in-app"
                  label="In-app"
                  checked={communityPref.deliverInApp}
                  onChange={(deliverInApp) =>
                    upsertPreference(
                      "COMMUNITY",
                      { communityId: selectedCommunityId },
                      { deliverInApp },
                    )
                  }
                />
                <MuteUntilEditor
                  value={communityPref.muteUntil}
                  onChange={(muteUntil) =>
                    upsertPreference(
                      "COMMUNITY",
                      { communityId: selectedCommunityId },
                      { muteUntil },
                    )
                  }
                />
              </>
            ) : (
              <p className="text-xs text-glitch-muted">
                Inherited from Global —{" "}
                {
                  resolveEffectivePreference(preferences, {
                    communityId: selectedCommunityId,
                    communityName: selectedWorld.name,
                  }).label
                }
              </p>
            )}

            <ChannelOverrides
              communityId={selectedCommunityId}
              channels={selectedWorld.publicChannels}
              channelPrefs={channelPrefs}
              preferences={preferences}
              upsertPreference={upsertPreference}
              removeOverride={removeOverride}
            />
          </div>
        ) : null}
      </section>

      <div className="flex flex-wrap gap-2 border-t border-glitch-border/60 pt-4">
        <Button type="button" size="sm" variant="outline" onClick={resetFixtures}>
          Restore fixture prefs
        </Button>
        {lastNotice ? (
          <p className="w-full text-[11px] text-glitch-muted" role="status">
            {lastNotice}
          </p>
        ) : null}
      </div>
    </div>
  );
}

function ChannelOverrides({
  communityId,
  channels,
  channelPrefs,
  preferences,
  upsertPreference,
  removeOverride,
}: {
  communityId: string;
  channels: { id: string; name: string }[];
  channelPrefs: NotificationPreference[];
  preferences: NotificationPreference[];
  upsertPreference: ReturnType<
    typeof useNotificationPreviewStore.getState
  >["upsertPreference"];
  removeOverride: ReturnType<
    typeof useNotificationPreviewStore.getState
  >["removeOverride"];
}) {
  if (channels.length === 0) {
    return (
      <p className="text-xs text-glitch-muted">
        No public channels listed for channel overrides in this fixture.
      </p>
    );
  }

  return (
    <div className="space-y-2 border-t border-glitch-border/50 pt-3">
      <p className="text-xs font-medium text-glitch-text">Channel overrides</p>
      <ul className="space-y-2">
        {channels.map((ch) => {
          const row = channelPrefs.find((p) => p.channelId === ch.id);
          const eff = resolveEffectivePreference(preferences, {
            communityId,
            channelId: ch.id,
            channelName: ch.name,
          });
          return (
            <li
              key={ch.id}
              className="rounded-lg border border-glitch-border/50 px-3 py-2"
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <p className="text-sm text-glitch-text">#{ch.name}</p>
                  <p className="text-[10px] text-glitch-muted">{eff.label}</p>
                </div>
                {row ? (
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    className="h-7 text-[10px]"
                    onClick={() =>
                      removeOverride("CHANNEL", {
                        communityId,
                        channelId: ch.id,
                      })
                    }
                  >
                    Remove override
                  </Button>
                ) : (
                  <Button
                    type="button"
                    size="sm"
                    variant="outline"
                    className="h-7 text-[10px]"
                    onClick={() =>
                      upsertPreference(
                        "CHANNEL",
                        { communityId, channelId: ch.id },
                        { mentionsOnly: true, digestMode: "INSTANT" },
                      )
                    }
                  >
                    Customize
                  </Button>
                )}
              </div>
              {row ? (
                <div className="mt-2 space-y-2">
                  <Toggle
                    id={`ch-mo-${ch.id}`}
                    label="Mentions only"
                    checked={row.mentionsOnly}
                    onChange={(mentionsOnly) =>
                      upsertPreference(
                        "CHANNEL",
                        { communityId, channelId: ch.id },
                        { mentionsOnly },
                      )
                    }
                  />
                  <MuteUntilEditor
                    value={row.muteUntil}
                    onChange={(muteUntil) =>
                      upsertPreference(
                        "CHANNEL",
                        { communityId, channelId: ch.id },
                        { muteUntil },
                      )
                    }
                  />
                </div>
              ) : null}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function Toggle({
  id,
  label,
  description,
  checked,
  onChange,
}: {
  id: string;
  label: string;
  description?: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="flex items-start justify-between gap-4">
      <div className="min-w-0">
        <Label htmlFor={id} className="text-sm text-glitch-text">
          {label}
        </Label>
        {description ? (
          <p className="mt-0.5 text-xs text-glitch-muted">{description}</p>
        ) : null}
      </div>
      <button
        type="button"
        id={id}
        role="switch"
        aria-checked={checked}
        onClick={() => onChange(!checked)}
        className={cn(
          "relative h-6 w-10 shrink-0 rounded-full motion-safe:transition-colors",
          checked ? "bg-glitch-accent" : "bg-glitch-border",
        )}
      >
        <span
          className={cn(
            "absolute top-0.5 left-0.5 size-5 rounded-full bg-glitch-bg shadow motion-safe:transition-transform",
            checked && "translate-x-4",
          )}
        />
      </button>
    </div>
  );
}

function QuietHoursEditor({
  value,
  onChange,
}: {
  value: NotificationPreference["quietHours"];
  onChange: (v: NotificationPreference["quietHours"]) => void;
}) {
  const enabled = Boolean(value);
  return (
    <div className="space-y-2 rounded-lg border border-glitch-border/50 p-3">
      <Toggle
        id="quiet-hours"
        label="Quiet hours"
        description="N2 preview — does not schedule notifications."
        checked={enabled}
        onChange={(on) =>
          onChange(
            on
              ? { start: "22:00", end: "07:00", timezone: "UTC" }
              : null,
          )
        }
      />
      {value ? (
        <div className="flex flex-wrap items-end gap-3 pt-1">
          <div>
            <Label htmlFor="qh-start" className="text-[11px]">
              Start
            </Label>
            <input
              id="qh-start"
              type="time"
              value={value.start}
              className="mt-1 h-8 rounded-lg border border-input bg-glitch-bg px-2 text-sm"
              onChange={(e) =>
                onChange({ ...value, start: e.target.value })
              }
            />
          </div>
          <div>
            <Label htmlFor="qh-end" className="text-[11px]">
              End
            </Label>
            <input
              id="qh-end"
              type="time"
              value={value.end}
              className="mt-1 h-8 rounded-lg border border-input bg-glitch-bg px-2 text-sm"
              onChange={(e) => onChange({ ...value, end: e.target.value })}
            />
          </div>
          <p className="pb-1.5 text-[11px] text-glitch-muted">
            Timezone: {value.timezone}
          </p>
        </div>
      ) : null}
    </div>
  );
}

function MuteUntilEditor({
  value,
  onChange,
}: {
  value: string | null;
  onChange: (v: string | null) => void;
}) {
  const hasMute = Boolean(value);
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Button
        type="button"
        size="sm"
        variant={hasMute ? "default" : "outline"}
        className="h-7 text-[11px]"
        onClick={() => {
          if (hasMute) onChange(null);
          else {
            // Fixed offset from fixture clock baseline (local preview).
            onChange("2026-11-04T06:00:00.000Z");
          }
        }}
      >
        {hasMute ? "Unmute" : "Mute until tomorrow"}
      </Button>
      {value ? (
        <span className="text-[10px] text-glitch-muted">
          Until {new Date(value).toISOString().slice(0, 16)}Z
        </span>
      ) : null}
    </div>
  );
}
