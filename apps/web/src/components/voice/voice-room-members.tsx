"use client";

import { HeadphoneOff, MicOff, Video } from "lucide-react";
import { useShallow } from "zustand/react/shallow";

import { UserAvatar } from "@/components/common/user-avatar";
import { VoiceWave } from "@/components/voice/voice-wave";
import { useT } from "@/i18n/provider";
import { membersOf, type VoiceMember } from "@/lib/voice/roster";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

/** Speaking ring + name + mute/deafen icons; one row re-renders when that person talks. */
function MemberRow({ m }: { m: VoiceMember }) {
  const t = useT();
  const speaking = useVoiceStore((s) => Boolean(s.speaking[m.userId]));
  const profile = useVoiceStore((s) => s.profiles[m.userId]);
  const name = profile?.displayName || "…";
  const muted = m.selfMute || m.serverMute || !m.canSpeak;
  const deaf = m.selfDeaf || m.serverDeaf;
  return (
    <li className="flex h-7 items-center gap-2 rounded-md px-2 text-[13px] text-glitch-muted hover:bg-glitch-surface/70 hover:text-glitch-text">
      <UserAvatar
        name={name}
        dicebearSeed={profile?.avatarSeed}
        size="xs"
        className={cn(
          "rounded-full transition-shadow duration-150 [&_[data-slot=avatar]]:size-5",
          speaking && "ring-2 ring-glitch-success ring-offset-1 ring-offset-glitch-bg",
          m.connecting && "opacity-50",
        )}
      />
      <span className={cn("min-w-0 truncate", speaking && "text-glitch-text")}>{name}</span>
      <VoiceWave userId={m.userId} />
      <span className="flex-1" />
      {m.screen ? (
        <span
          className="shrink-0 rounded bg-glitch-danger px-1 py-px text-[9px] font-bold tracking-wide text-white"
          title={t("voice.video.isSharing", { name })}
        >
          LIVE
        </span>
      ) : null}
      {m.camera ? <Video className="size-3.5 shrink-0 opacity-80" aria-label={t("voice.video.cameraOnBadge")} /> : null}
      {deaf ? (
        <HeadphoneOff
          className={cn("size-3.5 shrink-0", m.serverDeaf ? "text-glitch-danger" : "opacity-80")}
          aria-label={t(m.serverDeaf ? "voice.serverDeafened" : "voice.deafened")}
        />
      ) : muted ? (
        <MicOff
          className={cn("size-3.5 shrink-0", m.serverMute ? "text-glitch-danger" : "opacity-80")}
          aria-label={t(m.serverMute ? "voice.serverMuted" : "voice.muted")}
        />
      ) : null}
    </li>
  );
}

/** Who is in a voice channel, listed under it in the sidebar (Discord-style). */
export function VoiceRoomMembers({ channelId }: { channelId: string }) {
  const t = useT();
  const members = useVoiceStore(useShallow((s) => membersOf(s.rosters, channelId)));
  if (members.length === 0) return null;
  return (
    <ul className="mb-1 ml-5 flex flex-col gap-px" aria-label={t("voice.inChannel", { count: members.length })}>
      {members.map((m) => (
        <MemberRow key={m.userId} m={m} />
      ))}
    </ul>
  );
}

/** "3/25" counter for a voice channel row (only shown when someone is inside). */
export function useVoiceCount(channelId: string): number {
  return useVoiceStore((s) => Object.keys(s.rosters[channelId] ?? {}).length);
}
