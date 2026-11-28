"use client";

import { useEffect, useRef, useState } from "react";

import { MicTest } from "@/components/voice/mic-test";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Switch } from "@/components/ui/switch";
import { useT } from "@/i18n/provider";
import { diagnostics, listDevices, updatePrefs, type Diagnostics } from "@/lib/voice/controller";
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
  const [devices, setDevices] = useState<{ inputs: MediaDeviceInfo[]; outputs: MediaDeviceInfo[]; cameras: MediaDeviceInfo[] }>({
    inputs: [],
    outputs: [],
    cameras: [],
  });
  const [tab, setTab] = useState<"audio" | "video" | "diag">("audio");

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

        <div role="tablist" aria-label={t("voice.settings.title")} className="flex gap-1 rounded-lg bg-glitch-surface-2/60 p-1">
          {(["audio", "video", "diag"] as const).map((k) => (
            <button
              key={k}
              type="button"
              role="tab"
              aria-selected={tab === k}
              onClick={() => setTab(k)}
              className={cn(
                "flex-1 rounded-md px-3 py-1.5 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                tab === k ? "bg-glitch-bg text-glitch-text shadow-sm" : "text-glitch-muted hover:text-glitch-text",
              )}
            >
              {t(`voice.settings.tab.${k}`)}
            </button>
          ))}
        </div>

        {tab === "video" ? (
          <VideoSettings cameras={devices.cameras} />
        ) : tab === "diag" ? (
          <DiagnosticsPanel />
        ) : (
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
            <MicTest />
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
        )}
      </DialogContent>
    </Dialog>
  );
}

/** Camera choice with a live preview (stopped when the tab closes), screen share quality and audio. */
function VideoSettings({ cameras }: { cameras: MediaDeviceInfo[] }) {
  const t = useT();
  const prefs = useVoiceStore((s) => s.prefs);
  const [preview, setPreview] = useState<MediaStream | null>(null);
  const [previewError, setPreviewError] = useState(false);
  const videoRef = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    if (videoRef.current) videoRef.current.srcObject = preview;
    return () => preview?.getTracks().forEach((tr) => tr.stop());
  }, [preview]);

  const startPreview = async (deviceId: string | null) => {
    preview?.getTracks().forEach((tr) => tr.stop());
    setPreviewError(false);
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        video: deviceId ? { deviceId: { exact: deviceId }, width: 640, height: 360 } : { width: 640, height: 360 },
      });
      setPreview(stream);
    } catch {
      setPreview(null);
      setPreviewError(true);
    }
  };

  return (
    <div className="space-y-6">
      <div className="space-y-2">
        <label className="block space-y-1.5">
          <span className="text-xs font-medium text-glitch-muted">{t("voice.settings.camera")}</span>
          <select
            className={SELECT}
            value={prefs.cameraDeviceId ?? ""}
            onChange={(e) => {
              const id = e.target.value || null;
              void updatePrefs({ cameraDeviceId: id });
              if (preview) void startPreview(id);
            }}
          >
            <option value="">{t("voice.settings.default")}</option>
            {cameras
              .filter((d) => d.deviceId && d.deviceId !== "default")
              .map((d, i) => (
                <option key={d.deviceId} value={d.deviceId}>
                  {d.label || t("voice.settings.cameraN", { n: i + 1 })}
                </option>
              ))}
          </select>
        </label>
        <div className="relative aspect-video overflow-hidden rounded-lg border border-glitch-border bg-black">
          {preview ? (
            <video ref={videoRef} autoPlay playsInline muted className="size-full -scale-x-100 object-cover" />
          ) : (
            <div className="flex size-full flex-col items-center justify-center gap-2 p-4 text-center">
              {previewError ? <p className="text-xs text-glitch-danger">{t("voice.camera.denied")}</p> : null}
              <button
                type="button"
                onClick={() => void startPreview(prefs.cameraDeviceId)}
                className="rounded-md bg-glitch-surface-2 px-3 py-1.5 text-sm text-glitch-text outline-none hover:bg-glitch-surface-2/70 focus-visible:ring-2 focus-visible:ring-glitch-accent"
              >
                {t("voice.settings.testCamera")}
              </button>
            </div>
          )}
          {preview ? (
            <button
              type="button"
              onClick={() => setPreview(null)}
              className="absolute right-2 bottom-2 rounded-md bg-black/60 px-2 py-1 text-xs text-white outline-none hover:bg-black/80 focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              {t("voice.settings.stopPreview")}
            </button>
          ) : null}
        </div>
      </div>

      <fieldset className="space-y-2">
        <legend className="mb-2 text-xs font-semibold tracking-wide text-glitch-muted uppercase">{t("voice.settings.screenQuality")}</legend>
        {(["text", "motion"] as const).map((k) => (
          <label
            key={k}
            className={cn(
              "flex cursor-pointer items-start gap-3 rounded-lg border px-3 py-2.5 text-sm",
              prefs.screenPreset === k ? "border-glitch-accent bg-glitch-accent/10" : "border-glitch-border hover:bg-glitch-surface-2",
            )}
          >
            <input
              type="radio"
              name="voice-screen-preset"
              checked={prefs.screenPreset === k}
              onChange={() => void updatePrefs({ screenPreset: k })}
              className="mt-0.5 accent-[var(--glitch-accent)]"
            />
            <span>
              <span className="block text-glitch-text">{t(`voice.settings.screen.${k}`)}</span>
              <span className="block text-xs text-glitch-muted">{t(`voice.settings.screen.${k}Hint`)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <ToggleRow
        id="voice-screen-audio"
        label={t("voice.settings.screenAudio")}
        hint={t("voice.settings.screenAudioHint")}
        checked={prefs.screenAudio}
        onChange={(v) => void updatePrefs({ screenAudio: v })}
      />
    </div>
  );
}

/** What the browser and the connection report, for "I can't hear / can't connect" cases. */
function DiagnosticsPanel() {
  const t = useT();
  const [result, setResult] = useState<Diagnostics | null>(null);
  const [running, setRunning] = useState(false);
  const run = async () => {
    setRunning(true);
    try {
      setResult(await diagnostics());
    } finally {
      setRunning(false);
    }
  };
  const row = (label: string, value: string, bad = false) => (
    <div className="flex items-center justify-between gap-4 border-b border-glitch-border/50 py-2 text-sm last:border-0">
      <span className="text-glitch-muted">{label}</span>
      <span className={cn("text-right tabular-nums", bad ? "text-glitch-danger" : "text-glitch-text")}>{value}</span>
    </div>
  );
  const perm = (v: string) => t(`voice.diag.perm.${v === "granted" || v === "denied" || v === "prompt" ? v : "unknown"}`);
  return (
    <div className="space-y-4">
      <p className="text-sm text-glitch-muted">{t("voice.diag.intro")}</p>
      <button
        type="button"
        onClick={() => void run()}
        disabled={running}
        className="rounded-md bg-glitch-accent px-3 py-1.5 text-sm font-semibold text-glitch-bg outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:opacity-60"
      >
        {running ? t("voice.diag.running") : t("voice.diag.run")}
      </button>
      {result ? (
        <div role="status" className="rounded-lg border border-glitch-border px-3">
          {row(t("voice.diag.secure"), result.secure ? t("voice.diag.yes") : t("voice.diag.insecure"), !result.secure)}
          {row(t("voice.diag.mic"), perm(result.micPermission), result.micPermission === "denied")}
          {row(t("voice.diag.camera"), perm(result.cameraPermission), result.cameraPermission === "denied")}
          {row(t("voice.diag.connected"), result.connected ? t("voice.diag.yes") : t("voice.diag.no"))}
          {result.connected ? (
            <>
              {row(t("voice.diag.transport"), result.transport ?? "—")}
              {row(t("voice.diag.rtt"), result.rttMs !== null ? `${result.rttMs} ms` : "—", (result.rttMs ?? 0) > 300)}
              {row(t("voice.diag.loss"), result.packetsLostPct !== null ? `${result.packetsLostPct}%` : "—", (result.packetsLostPct ?? 0) > 3)}
              {row(t("voice.diag.send"), result.sendKbps !== null ? `${result.sendKbps} kbps` : "—")}
              {row(t("voice.diag.recv"), result.recvKbps !== null ? `${result.recvKbps} kbps` : "—")}
            </>
          ) : null}
        </div>
      ) : null}
      {result && !result.secure ? <p className="text-xs text-glitch-danger">{t("voice.mic.insecure")}</p> : null}
    </div>
  );
}
