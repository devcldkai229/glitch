"use client";

import {
  HeadphoneOff,
  Headphones,
  Loader2,
  MessageSquareText,
  Mic,
  MicOff,
  MoreHorizontal,
  PhoneOff,
  Settings2,
  Users,
  Volume2,
} from "lucide-react";
import { useShallow } from "zustand/react/shallow";

import { UserAvatar } from "@/components/common/user-avatar";
import { useJoinVoice } from "@/components/voice/use-join-voice";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import type { ChannelNode, CommunityWorld } from "@/data/community/types";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useT } from "@/i18n/provider";
import { leaveVoice, moderate, toggleDeaf, toggleMute } from "@/lib/voice/controller";
import { membersOf, type VoiceMember } from "@/lib/voice/roster";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

const DEFAULT_LIMIT = 25;

function Tile({ m, channelId, isSelf }: { m: VoiceMember; channelId: string; isSelf: boolean }) {
  const t = useT();
  const can = useMessagingCan();
  const speaking = useVoiceStore((s) => Boolean(s.speaking[m.userId]));
  const profile = useVoiceStore((s) => s.profiles[m.userId]);
  const name = profile?.displayName || "…";
  const muted = m.selfMute || m.serverMute || !m.canSpeak;
  const deaf = m.selfDeaf || m.serverDeaf;
  const canMute = can("MUTE_MEMBERS");
  const canDeafen = can("DEAFEN_MEMBERS");
  const canMove = can("MOVE_MEMBERS");
  const showMenu = !isSelf && (canMute || canDeafen || canMove);

  return (
    <li
      className={cn(
        "group relative flex aspect-video min-h-36 flex-col items-center justify-center rounded-xl border bg-glitch-surface transition-[border-color,box-shadow] duration-150",
        speaking ? "border-glitch-success shadow-[0_0_0_2px_var(--glitch-success)]" : "border-glitch-border/70",
        m.connecting && "opacity-60",
      )}
    >
      <UserAvatar name={name} dicebearSeed={profile?.avatarSeed} size="xl" />
      <div className="absolute inset-x-2 bottom-2 flex items-center gap-1.5">
        <span className="min-w-0 truncate rounded-md bg-glitch-bg/80 px-2 py-0.5 text-xs font-medium text-glitch-text">
          {name}
          {isSelf ? ` (${t("voice.you")})` : ""}
        </span>
        {m.connecting ? <Loader2 className="size-3.5 text-glitch-muted motion-safe:animate-spin" aria-label={t("voice.connecting")} /> : null}
        {deaf ? (
          <span className="rounded-md bg-glitch-bg/80 p-1" title={t(m.serverDeaf ? "voice.serverDeafened" : "voice.deafened")}>
            <HeadphoneOff className={cn("size-3.5", m.serverDeaf ? "text-glitch-danger" : "text-glitch-text")} aria-hidden />
          </span>
        ) : null}
        {muted && !deaf ? (
          <span className="rounded-md bg-glitch-bg/80 p-1" title={t(m.serverMute ? "voice.serverMuted" : "voice.muted")}>
            <MicOff className={cn("size-3.5", m.serverMute ? "text-glitch-danger" : "text-glitch-text")} aria-hidden />
          </span>
        ) : null}
      </div>
      {showMenu ? (
        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <button
                type="button"
                aria-label={t("voice.mod.menu", { name })}
                className="absolute top-2 right-2 inline-flex size-7 items-center justify-center rounded-md bg-glitch-bg/80 text-glitch-muted opacity-0 outline-none transition-opacity group-hover:opacity-100 hover:text-glitch-text focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-glitch-accent data-[popup-open]:opacity-100"
              />
            }
          >
            <MoreHorizontal className="size-4" aria-hidden />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="min-w-48">
            {canMute ? (
              <DropdownMenuItem onClick={() => void moderate(channelId, m.userId, m.serverMute ? "unmute" : "mute")}>
                <MicOff className="size-4" aria-hidden />
                {m.serverMute ? t("voice.mod.unmute") : t("voice.mod.mute")}
              </DropdownMenuItem>
            ) : null}
            {canDeafen ? (
              <DropdownMenuItem onClick={() => void moderate(channelId, m.userId, m.serverDeaf ? "undeafen" : "deafen")}>
                <HeadphoneOff className="size-4" aria-hidden />
                {m.serverDeaf ? t("voice.mod.undeafen") : t("voice.mod.deafen")}
              </DropdownMenuItem>
            ) : null}
            {canMove ? (
              <>
                <DropdownMenuSeparator />
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => void moderate(channelId, m.userId, "disconnect")}
                >
                  <PhoneOff className="size-4" aria-hidden />
                  {t("voice.mod.disconnect")}
                </DropdownMenuItem>
              </>
            ) : null}
          </DropdownMenuContent>
        </DropdownMenu>
      ) : null}
    </li>
  );
}

function RoundButton({
  label,
  onClick,
  tone = "neutral",
  children,
}: {
  label: string;
  onClick: () => void;
  tone?: "neutral" | "off" | "danger";
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      title={label}
      className={cn(
        "inline-flex size-12 items-center justify-center rounded-full outline-none transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent",
        tone === "danger"
          ? "bg-glitch-danger text-white hover:bg-glitch-danger/85"
          : tone === "off"
            ? "bg-glitch-text text-glitch-bg hover:bg-glitch-text/85"
            : "bg-glitch-surface-2 text-glitch-text hover:bg-glitch-surface-2/70",
      )}
    >
      {children}
    </button>
  );
}

/**
 * A voice channel's page: who is in the room (speaking rings, mute icons),
 * join / call controls, moderator actions, and a toggle for the channel's
 * text chat (rendered by the caller).
 */
export function VoiceStage({
  community,
  channel,
  chatOpen,
  onToggleChat,
}: {
  community: CommunityWorld;
  channel: ChannelNode;
  chatOpen: boolean;
  onToggleChat: () => void;
}) {
  const t = useT();
  const can = useMessagingCan();
  const join = useJoinVoice();
  const members = useVoiceStore(useShallow((s) => membersOf(s.rosters, channel.id)));
  const selfId = useVoiceStore((s) => s.selfId);
  const status = useVoiceStore((s) => s.status);
  const inThisRoom = useVoiceStore((s) => s.target?.channelId === channel.id && s.status !== "idle");
  const joining = useVoiceStore((s) => s.joiningChannelId === channel.id);
  const selfMute = useVoiceStore((s) => s.selfMute);
  const selfDeaf = useVoiceStore((s) => s.selfDeaf);
  const setStore = useVoiceStore((s) => s.set);

  const limit = channel.userLimit ?? DEFAULT_LIMIT;
  const full = members.length >= limit && !inThisRoom;
  const canConnect = can("CONNECT_VOICE") && channel.state !== "ARCHIVED";

  const onJoin = () =>
    void join({
      channelId: channel.id,
      channelName: channel.name,
      communityId: community.id,
      communitySlug: community.slug,
      communityName: community.name,
    });

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-glitch-bg">
      <div className="flex items-center justify-between gap-2 px-4 pt-3">
        <p className="flex items-center gap-1.5 text-xs text-glitch-muted">
          <Users className="size-3.5" aria-hidden />
          {t("voice.capacity", { count: members.length, limit })}
        </p>
        <Button
          type="button"
          size="sm"
          variant={chatOpen ? "secondary" : "ghost"}
          onClick={onToggleChat}
          aria-pressed={chatOpen}
        >
          <MessageSquareText className="size-4" aria-hidden />
          {t("voice.chat")}
        </Button>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto p-4">
        {members.length === 0 ? (
          <div className="flex h-full min-h-64 flex-col items-center justify-center text-center">
            <span className="mb-4 inline-flex size-16 items-center justify-center rounded-full bg-glitch-surface-2">
              <Volume2 className="size-8 text-glitch-accent" aria-hidden />
            </span>
            <h2 className="font-display text-xl font-semibold text-glitch-text">{channel.name}</h2>
            <p className="mt-2 max-w-sm text-sm text-glitch-muted">{t("voice.emptyBody")}</p>
          </div>
        ) : (
          <ul
            className="grid gap-3 [grid-template-columns:repeat(auto-fill,minmax(min(100%,220px),1fr))]"
            aria-label={t("voice.inChannel", { count: members.length })}
          >
            {members.map((m) => (
              <Tile key={m.userId} m={m} channelId={channel.id} isSelf={m.userId === selfId} />
            ))}
          </ul>
        )}
      </div>

      <div className="flex shrink-0 items-center justify-center gap-3 border-t border-glitch-border/60 px-4 py-3">
        {inThisRoom ? (
          <>
            <RoundButton
              label={selfMute || selfDeaf ? t("voice.unmute") : t("voice.mute")}
              onClick={toggleMute}
              tone={selfMute || selfDeaf ? "off" : "neutral"}
            >
              {selfMute || selfDeaf ? <MicOff className="size-5" aria-hidden /> : <Mic className="size-5" aria-hidden />}
            </RoundButton>
            <RoundButton
              label={selfDeaf ? t("voice.undeafen") : t("voice.deafen")}
              onClick={toggleDeaf}
              tone={selfDeaf ? "off" : "neutral"}
            >
              {selfDeaf ? <HeadphoneOff className="size-5" aria-hidden /> : <Headphones className="size-5" aria-hidden />}
            </RoundButton>
            <RoundButton label={t("voice.openSettings")} onClick={() => setStore({ settingsOpen: true })}>
              <Settings2 className="size-5" aria-hidden />
            </RoundButton>
            <RoundButton label={t("voice.disconnect")} onClick={() => void leaveVoice()} tone="danger">
              <PhoneOff className="size-5" aria-hidden />
            </RoundButton>
            {status !== "connected" ? (
              <span className="flex items-center gap-1.5 text-xs text-glitch-warning" role="status">
                <Loader2 className="size-3.5 motion-safe:animate-spin" aria-hidden />
                {status === "reconnecting" ? t("voice.reconnecting") : t("voice.connecting")}
              </span>
            ) : null}
          </>
        ) : !canConnect ? (
          <p className="text-sm text-glitch-muted">{t("voice.noConnectPermission")}</p>
        ) : (
          <Button type="button" onClick={onJoin} disabled={joining || full} className="min-w-40">
            {joining ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Volume2 className="size-4" aria-hidden />}
            {full ? t("voice.full") : t("voice.join")}
          </Button>
        )}
      </div>
    </div>
  );
}
