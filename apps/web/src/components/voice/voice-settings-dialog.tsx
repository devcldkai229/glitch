"use client";

import { useEffect, useState } from "react";

import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Switch } from "@/components/ui/switch";
import { useT } from "@/i18n/provider";
import { listDevices, updatePrefs } from "@/lib/voice/controller";
import { isValidPttKey, mouseCode, type VoicePrefs } from "@/lib/voice/prefs";
import { keyLabel } from "@/lib/voice/roster";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

const SELECT = "w-full rounded-lg border border-glitch-border bg-glitch-bg px-3 py-2 text-sm text-glitch-text";

function KeyCapture({ value, onChange }: { value: string; onChange: (code: string) => void }) {
  const t = useT();
  const [listening, setListening] = useState(false);
  useEffect(() => {
    if (!listening) return;
    const onKey = (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopPropagation();
      if (e.code !== "Escape" && isValidPttKey(e.code)) onChange(e.code);
      setListening(false);
    };
    const onMouse = (e: MouseEvent) => {
      const code = mouseCode(e.button);
      if (!code) return;
      e.preventDefault();
      onChange(code);
      setListening(false);
    };
    window.addEventListener("keydown", onKey, true);
    window.addEventListener("mousedown", onMouse, true);
    return () => {
      window.removeEventListener("keydown", onKey, true);
      window.removeEventListener("mousedown", onMouse, true);
    };
  }, [listening, onChange]);
  return (
    <button
      type="button"
      onClick={() => setListening(true)}
      className={cn(
        "min-w-28 rounded-lg border px-3 py-2 text-sm font-semibold outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
        listening ? "border-glitch-accent text-glitch-accent" : "border-glitch-border text-glitch-text hover:bg-glitch-surface-2",
      )}
    >
      {listening ? t("voice.settings.pressKey") : keyLabel(value)}
    </button>
  );
}

function ToggleRow({ id, label, hint, checked, onChange }: { id: string; label: string; hint?: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <div className="flex items-start justify-between gap-4">
      <label htmlFor={id} className="min-w-0">
        <span className="block text-sm text-glitch-text">{label}</span>
        {hint ? <span className="block text-xs text-glitch-muted">{hint}</span> : null}
      </label>
      <Switch id={id} checked={checked} onCheckedChange={(v) => onChange(Boolean(v))} />
    </div>
  );
}

/** Voice & audio settings: input mode (voice activity / push-to-talk), devices, processing. */
export function VoiceSettingsDialog() {
  const t = useT();
  const open = useVoiceStore((s) => s.settingsOpen);
  const prefs = useVoiceStore((s) => s.prefs);
  const setStore = useVoiceStore((s) => s.set);
  const [devices, setDevices] = useState<{ inputs: MediaDeviceInfo[]; outputs: MediaDeviceInfo[] }>({ inputs: [], outputs: [] });

  useEffect(() => {
    if (!open) return;
    let alive = true;
    void listDevices().then((d) => {
      if (alive) setDevices(d);
    });
    return () => {
      alive = false;
    };
  }, [open]);

  const patch = (p: Partial<VoicePrefs>) => void updatePrefs(p);

  return (
    <Dialog open={open} onOpenChange={(v) => setStore({ settingsOpen: v })}>
      <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("voice.settings.title")}</DialogTitle>
          <DialogDescription>{t("voice.settings.description")}</DialogDescription>
        </DialogHeader>

        <div className="space-y-6">
          <fieldset className="space-y-2">
            <legend className="mb-2 text-xs font-semibold tracking-wide text-glitch-muted uppercase">
              {t("voice.settings.inputMode")}
            </legend>
            {(["vad", "ptt"] as const).map((mode) => (
              <label
                key={mode}
                className={cn(
                  "flex cursor-pointer items-center gap-3 rounded-lg border px-3 py-2.5 text-sm",
                  prefs.inputMode === mode ? "border-glitch-accent bg-glitch-accent/10" : "border-glitch-border hover:bg-glitch-surface-2",
                )}
              >
                <input
                  type="radio"
                  name="voice-input-mode"
                  value={mode}
                  checked={prefs.inputMode === mode}
                  onChange={() => patch({ inputMode: mode })}
                  className="accent-[var(--glitch-accent)]"
                />
                <span>{t(mode === "vad" ? "voice.settings.vad" : "voice.settings.ptt")}</span>
              </label>
            ))}
            {prefs.inputMode === "ptt" ? (
              <div className="mt-3 grid gap-4 rounded-lg border border-glitch-border/70 p-3 sm:grid-cols-2">
                <div className="space-y-1.5">
                  <span className="block text-xs font-medium text-glitch-muted">{t("voice.settings.shortcut")}</span>
                  <KeyCapture value={prefs.pttKey} onChange={(code) => patch({ pttKey: code })} />
                </div>
                <label className="block space-y-1.5">
                  <span className="block text-xs font-medium text-glitch-muted">
                    {t("voice.settings.releaseDelay", { ms: prefs.pttReleaseMs })}
                  </span>
                  <input
                    type="range"
                    min={0}
                    max={1000}
                    step={50}
                    value={prefs.pttReleaseMs}
                    onChange={(e) => patch({ pttReleaseMs: Number(e.target.value) })}
                    className="w-full accent-[var(--glitch-accent)]"
                  />
                </label>
                <p className="text-xs text-glitch-muted sm:col-span-2">{t("voice.settings.pttFocusNote")}</p>
              </div>
            ) : null}
          </fieldset>

          <div className="grid gap-4 sm:grid-cols-2">
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-glitch-muted">{t("voice.settings.input")}</span>
              <select
                className={SELECT}
                value={prefs.inputDeviceId ?? ""}
                onChange={(e) => patch({ inputDeviceId: e.target.value || null })}
              >
                <option value="">{t("voice.settings.default")}</option>
                {devices.inputs
                  .filter((d) => d.deviceId && d.deviceId !== "default")
                  .map((d, i) => (
                    <option key={d.deviceId} value={d.deviceId}>
                      {d.label || t("voice.settings.micN", { n: i + 1 })}
                    </option>
                  ))}
              </select>
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-glitch-muted">{t("voice.settings.output")}</span>
              <select
                className={SELECT}
                value={prefs.outputDeviceId ?? ""}
                onChange={(e) => patch({ outputDeviceId: e.target.value || null })}
                disabled={devices.outputs.length === 0}
              >
                <option value="">{t("voice.settings.default")}</option>
                {devices.outputs
                  .filter((d) => d.deviceId && d.deviceId !== "default")
                  .map((d, i) => (
                    <option key={d.deviceId} value={d.deviceId}>
                      {d.label || t("voice.settings.speakerN", { n: i + 1 })}
                    </option>
                  ))}
              </select>
            </label>
          </div>

          <div className="space-y-4">
            <ToggleRow
              id="voice-ns"
              label={t("voice.settings.noiseSuppression")}
              hint={t("voice.settings.noiseSuppressionHint")}
              checked={prefs.noiseSuppression}
              onChange={(v) => patch({ noiseSuppression: v })}
            />
            <ToggleRow
              id="voice-ec"
              label={t("voice.settings.echoCancellation")}
              checked={prefs.echoCancellation}
              onChange={(v) => patch({ echoCancellation: v })}
            />
            <ToggleRow
              id="voice-agc"
              label={t("voice.settings.autoGain")}
              checked={prefs.autoGainControl}
              onChange={(v) => patch({ autoGainControl: v })}
            />
            <ToggleRow
              id="voice-sounds"
              label={t("voice.settings.sounds")}
              checked={prefs.sounds}
              onChange={(v) => patch({ sounds: v })}
            />
          </div>
          <p className="text-xs text-glitch-muted">{t("voice.settings.shortcutsNote")}</p>
        </div>
      </DialogContent>
    </Dialog>
  );
}
