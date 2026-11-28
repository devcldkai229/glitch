"use client";

import Link from "next/link";
import {
  HeadphoneOff,
  Headphones,
  Loader2,
  Mic,
  MicOff,
  MonitorOff,
  MonitorUp,
  PhoneOff,
  RotateCcw,
  Settings2,
  SignalHigh,
  SignalLow,
  SignalMedium,
  Video,
  VideoOff,
  Volume2,
} from "lucide-react";

import { VoiceSettingsDialog } from "@/components/voice/voice-settings-dialog";
import { VoiceWave } from "@/components/voice/voice-wave";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { useT } from "@/i18n/provider";
import {
  leaveVoice,
  retryJoin,
  retryMic,
  toggleCamera,
  toggleDeaf,
  toggleMute,
  toggleScreenShare,
  unlockAudio,
} from "@/lib/voice/controller";
import { keyLabel } from "@/lib/voice/roster";
import { cn } from "@/lib/utils";
import { useVoiceStore, type VoiceQuality } from "@/stores/voice-store";

function QualityIcon({ quality, className }: { quality: VoiceQuality; className?: string }) {
  if (quality === "poor" || quality === "lost") return <SignalLow className={cn(className, "text-glitch-danger")} aria-hidden />;
  if (quality === "good") return <SignalMedium className={cn(className, "text-glitch-warning")} aria-hidden />;
  return <SignalHigh className={cn(className, "text-glitch-success")} aria-hidden />;
}

function DockButton({
  label,
  onClick,
  active,
  danger,
  on,
  disabled,
  children,
}: {
  label: string;
  onClick: () => void;
  active?: boolean;
  danger?: boolean;
  on?: boolean;
  disabled?: boolean;
  children: React.ReactNode;
}) {
  return (
    <Tooltip>
      <TooltipTrigger
        render={
          <button
            type="button"
            onClick={onClick}
            disabled={disabled}
            aria-label={label}
            aria-pressed={active || on}
            className={cn(
              "inline-flex size-8 items-center justify-center rounded-md outline-none transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:cursor-not-allowed disabled:opacity-50",
              on
                ? "text-glitch-success hover:bg-glitch-surface-2"
                : danger
                ? "text-glitch-text hover:bg-glitch-danger/20 hover:text-glitch-danger"
                : active
                  ? "text-glitch-danger hover:bg-glitch-surface-2"
                  : "text-glitch-muted hover:bg-glitch-surface-2 hover:text-glitch-text",
            )}
          />
        }
      >
        {children}
      </TooltipTrigger>
      <TooltipContent side="top">{label}</TooltipContent>
    </Tooltip>
  );
}

/**
 * The call bar (Discord's "Voice Connected" panel). Rendered by AppShell on
 * every page; the call itself is owned by the voice controller, so this bar
 * mounting and unmounting with pages never affects the audio.
 */
export function VoiceDock() {
  const t = useT();
  const status = useVoiceStore((s) => s.status);
  const target = useVoiceStore((s) => s.target);
  const quality = useVoiceStore((s) => s.quality);
  const selfMute = useVoiceStore((s) => s.selfMute);
  const selfDeaf = useVoiceStore((s) => s.selfDeaf);
  const serverMute = useVoiceStore((s) => s.serverMute);
  const serverDeaf = useVoiceStore((s) => s.serverDeaf);
  const canSpeak = useVoiceStore((s) => s.canSpeak);
  const needsUnlock = useVoiceStore((s) => s.needsAudioUnlock);
  const inputMode = useVoiceStore((s) => s.prefs.inputMode);
  const pttKey = useVoiceStore((s) => s.prefs.pttKey);
  const pttHeld = useVoiceStore((s) => s.pttHeld);
  const pttBlurred = useVoiceStore((s) => s.pttBlurred);
  const micUnavailable = useVoiceStore((s) => s.micUnavailable);
  const cameraOn = useVoiceStore((s) => s.cameraOn);
  const screenOn = useVoiceStore((s) => s.screenOn);
  const videoPending = useVoiceStore((s) => s.videoPending);
  const lastFailure = useVoiceStore((s) => s.lastFailure);
  const selfId = useVoiceStore((s) => s.selfId);
  const setStore = useVoiceStore((s) => s.set);

  if (status === "idle" || !target) {
    if (lastFailure) {
      return (
        <section aria-label={t("voice.dockLabel")} className="shrink-0 border-t border-glitch-border/80 bg-glitch-surface/60 px-3 py-2">
          <div className="flex items-center gap-3">
            <p className="min-w-0 flex-1 text-xs text-glitch-danger" role="alert">
              {t(`voice.notice.${lastFailure}`)}
            </p>
            <button
              type="button"
              onClick={retryJoin}
              className="inline-flex items-center gap-1 rounded-md bg-glitch-surface-2 px-2.5 py-1 text-xs font-medium text-glitch-text outline-none hover:bg-glitch-surface-2/70 focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              <RotateCcw className="size-3.5" aria-hidden />
              {t("common.retry")}
            </button>
            <button
              type="button"
              onClick={() => setStore({ lastFailure: null })}
              className="text-xs text-glitch-muted outline-none hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              {t("voice.dismiss")}
            </button>
          </div>
          <VoiceSettingsDialog />
        </section>
      );
    }
    return <VoiceSettingsDialog />;
  }
  const canScreen = typeof navigator !== "undefined" && Boolean(navigator.mediaDevices?.getDisplayMedia);

  const live = status === "connected";
  const statusText =
    status === "reconnecting" ? t("voice.reconnecting") : live ? t("voice.connected") : t("voice.connecting");
  const href = `/app/communities/${target.communitySlug}/channels/${target.channelId}`;
  const micOff = selfMute || selfDeaf || serverMute || !canSpeak || micUnavailable !== null;

  let hint: string | null = null;
  if (serverMute) hint = t("voice.hint.serverMuted");
  else if (!canSpeak) hint = t("voice.hint.listenOnly");
  else if (micUnavailable) hint = t(`voice.mic.${micUnavailable}`);
  else if (inputMode === "ptt" && !selfMute && !selfDeaf) {
    hint = pttBlurred
      ? t("voice.hint.pttBlurred")
      : pttHeld
        ? t("voice.hint.pttTalking")
        : t("voice.hint.ptt", { key: keyLabel(pttKey) });
  }

  return (
    <section
      aria-label={t("voice.dockLabel")}
      className="shrink-0 border-t border-glitch-border/80 bg-glitch-surface/60 px-3 py-2 backdrop-blur"
    >
      <div className="flex items-center gap-3">
        <div className="min-w-0 flex-1">
          <p
            className={cn(
              "flex items-center gap-1.5 text-[13px] font-semibold",
              live ? "text-glitch-success" : "text-glitch-warning",
            )}
            role="status"
            aria-live="polite"
          >
            {live ? (
              <QualityIcon quality={quality} className="size-4" />
            ) : (
              <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden />
            )}
            {statusText}
            {selfId ? <VoiceWave userId={selfId} className="data-[active]:ml-1" /> : null}
          </p>
          <Link
            href={href}
            className="flex min-w-0 items-center gap-1 truncate text-xs text-glitch-muted outline-none hover:text-glitch-text hover:underline focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            <Volume2 className="size-3 shrink-0" aria-hidden />
            <span className="truncate">
              {target.channelName} / {target.communityName}
            </span>
          </Link>
        </div>

        {needsUnlock ? (
          <button
            type="button"
            onClick={() => void unlockAudio()}
            className="rounded-md bg-glitch-accent px-2.5 py-1 text-xs font-semibold text-glitch-bg outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-glitch-accent"
          >
            {t("voice.enableAudio")}
          </button>
        ) : null}

        <div className="flex items-center gap-0.5">
          <DockButton
            label={selfMute || selfDeaf ? t("voice.unmute") : t("voice.mute")}
            onClick={toggleMute}
            active={micOff}
          >
            {micOff ? <MicOff className="size-[18px]" aria-hidden /> : <Mic className="size-[18px]" aria-hidden />}
          </DockButton>
          <DockButton
            label={selfDeaf ? t("voice.undeafen") : t("voice.deafen")}
            onClick={toggleDeaf}
            active={selfDeaf || serverDeaf}
          >
            {selfDeaf || serverDeaf ? (
              <HeadphoneOff className="size-[18px]" aria-hidden />
            ) : (
              <Headphones className="size-[18px]" aria-hidden />
            )}
          </DockButton>
          <DockButton
            label={cameraOn ? t("voice.cameraOff") : t("voice.cameraOn")}
            onClick={() => void toggleCamera()}
            on={cameraOn}
            disabled={!live || videoPending !== null}
          >
            {videoPending === "camera" ? (
              <Loader2 className="size-[18px] motion-safe:animate-spin" aria-hidden />
            ) : cameraOn ? (
              <Video className="size-[18px]" aria-hidden />
            ) : (
              <VideoOff className="size-[18px]" aria-hidden />
            )}
          </DockButton>
          {canScreen ? (
            <DockButton
              label={screenOn ? t("voice.screenOff") : t("voice.screenOn")}
              onClick={() => void toggleScreenShare()}
              on={screenOn}
              disabled={!live || videoPending !== null}
            >
              {videoPending === "screen" ? (
                <Loader2 className="size-[18px] motion-safe:animate-spin" aria-hidden />
              ) : screenOn ? (
                <MonitorOff className="size-[18px]" aria-hidden />
              ) : (
                <MonitorUp className="size-[18px]" aria-hidden />
              )}
            </DockButton>
          ) : null}
          <DockButton label={t("voice.openSettings")} onClick={() => setStore({ settingsOpen: true })}>
            <Settings2 className="size-[18px]" aria-hidden />
          </DockButton>
          <DockButton label={t("voice.disconnect")} onClick={() => void leaveVoice()} danger>
            <PhoneOff className="size-[18px]" aria-hidden />
          </DockButton>
        </div>
      </div>
      {hint ? (
        <div className="mt-1 flex items-center gap-2">
          <p className={cn("min-w-0 flex-1 truncate text-[11px]", pttHeld ? "text-glitch-success" : "text-glitch-muted")}>{hint}</p>
          {micUnavailable && micUnavailable !== "insecure" ? (
            <button
              type="button"
              onClick={() => void retryMic()}
              className="shrink-0 text-[11px] font-medium text-glitch-accent outline-none hover:underline focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              {t("voice.mic.retry")}
            </button>
          ) : null}
        </div>
      ) : null}
      <VoiceSettingsDialog />
    </section>
  );
}
