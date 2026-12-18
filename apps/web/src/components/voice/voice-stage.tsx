"use client";

import {
  Eye,
  HeadphoneOff,
  Headphones,
  Loader2,
  MessageSquareText,
  Mic,
  MicOff,
  Minimize2,
  MonitorOff,
  MonitorUp,
  MoreHorizontal,
  PhoneOff,
  Settings2,
  Users,
  Video,
  VideoOff,
  Volume2,
} from "lucide-react";
import { useState } from "react";
import { useShallow } from "zustand/react/shallow";

import { UserAvatar } from "@/components/common/user-avatar";
import { InterpreterPanel, InterpreterToggle } from "@/components/voice/interpreter-panel";
import { MeetingNotesPanel, MeetingNotesToggle } from "@/components/voice/meeting-notes-panel";
import { useJoinVoice } from "@/components/voice/use-join-voice";
import { useVideoEntry, VideoControls, VideoView } from "@/components/voice/video-tile";
import { SpeakingRipple } from "@/components/voice/speaking-ripple";
import { VoiceTimer } from "@/components/voice/voice-timer";
import { VoiceWave } from "@/components/voice/voice-wave";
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
import {
  justLeft,
  leaveVoice,
  moderate,
  toggleCamera,
  toggleDeaf,
  toggleMute,
  toggleScreenShare,
  watchScreen,
} from "@/lib/voice/controller";
import { membersOf, type VoiceMember } from "@/lib/voice/roster";
import { cn } from "@/lib/utils";
import { useVoiceStore } from "@/stores/voice-store";

const DEFAULT_LIMIT = 25;

type TileKey = `${string}:camera` | `${string}:screen`;

function ModMenu({ m, channelId, name }: { m: VoiceMember; channelId: string; name: string }) {
  const t = useT();
  const can = useMessagingCan();
  const canMute = can("MUTE_MEMBERS");
  const canDeafen = can("DEAFEN_MEMBERS");
  const canMove = can("MOVE_MEMBERS");
  if (!canMute && !canDeafen && !canMove) return null;
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            aria-label={t("voice.mod.menu", { name })}
            onClick={(e) => e.stopPropagation()}
            className="absolute top-2 right-2 z-10 inline-flex size-7 items-center justify-center rounded-md bg-glitch-bg/80 text-glitch-muted opacity-0 outline-none transition-opacity group-hover:opacity-100 hover:text-glitch-text focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-glitch-accent data-[popup-open]:opacity-100"
          />
        }
      >
        <MoreHorizontal className="size-4" aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-52">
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
        {canMute && m.camera ? (
          <DropdownMenuItem onClick={() => void moderate(channelId, m.userId, "stop-camera")}>
            <VideoOff className="size-4" aria-hidden />
            {t("voice.mod.stopCamera")}
          </DropdownMenuItem>
        ) : null}
        {canMute && m.screen ? (
          <DropdownMenuItem onClick={() => void moderate(channelId, m.userId, "stop-screen")}>
            <MonitorOff className="size-4" aria-hidden />
            {t("voice.mod.stopScreen")}
          </DropdownMenuItem>
        ) : null}
        {canMove ? (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuItem variant="destructive" onClick={() => void moderate(channelId, m.userId, "disconnect")}>
              <PhoneOff className="size-4" aria-hidden />
              {t("voice.mod.disconnect")}
            </DropdownMenuItem>
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}

function StatusBadges({ m }: { m: VoiceMember }) {
  const t = useT();
  const muted = m.selfMute || m.serverMute || !m.canSpeak;
  const deaf = m.selfDeaf || m.serverDeaf;
  return (
    <>
      {m.connecting ? <Loader2 className="size-3.5 text-glitch-muted motion-safe:animate-spin" aria-label={t("voice.connecting")} /> : null}
      {deaf ? (
        <span className="rounded-md bg-glitch-bg/80 p-1" title={t(m.serverDeaf ? "voice.serverDeafened" : "voice.deafened")}>
          <HeadphoneOff className={cn("size-3.5", m.serverDeaf ? "text-glitch-danger" : "text-glitch-text")} aria-hidden />
        </span>
      ) : muted ? (
        <span className="rounded-md bg-glitch-bg/80 p-1" title={t(m.serverMute ? "voice.serverMuted" : "voice.muted")}>
          <MicOff className={cn("size-3.5", m.serverMute ? "text-glitch-danger" : "text-glitch-text")} aria-hidden />
        </span>
      ) : null}
    </>
  );
}

/** A person: camera video when on, otherwise the avatar. Click to focus. */
function PersonTile({
  m,
  channelId,
  isSelf,
  focused,
  compact,
  onFocus,
}: {
  m: VoiceMember;
  channelId: string;
  isSelf: boolean;
  focused: boolean;
  compact: boolean;
  onFocus: () => void;
}) {
  const t = useT();
  const speaking = useVoiceStore((s) => Boolean(s.speaking[m.userId]));
  const profile = useVoiceStore((s) => s.profiles[m.userId]);
  const camera = useVideoEntry(m.userId, "camera");
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const [box, setBox] = useState<HTMLElement | null>(null);
  const name = profile?.displayName || "…";
  return (
    <li
      ref={setBox}
      data-voice-user={m.userId}
      className={cn(
        "group relative flex min-h-0 items-center justify-center overflow-hidden rounded-xl border bg-glitch-surface transition-[border-color,box-shadow] duration-150",
        compact ? "aspect-video w-44 shrink-0" : focused ? "size-full" : "aspect-video min-h-36",
        speaking ? "border-glitch-success shadow-[0_0_0_2px_var(--glitch-success)]" : "border-glitch-border/70",
        m.connecting && "opacity-60",
      )}
    >
      <button
        type="button"
        onClick={onFocus}
        aria-label={focused ? t("voice.video.unfocus") : t("voice.video.focus", { name })}
        className="absolute inset-0 z-0 outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:ring-inset"
      />
      {camera ? (
        <VideoView entry={camera} fit={focused ? "contain" : "cover"} onVideo={setVideo} className="pointer-events-none absolute inset-0" />
      ) : (
        <SpeakingRipple userId={m.userId} className="pointer-events-none">
          <UserAvatar name={name} dicebearSeed={profile?.avatarSeed} size={compact ? "md" : "xl"} />
        </SpeakingRipple>
      )}
      <div className="pointer-events-none absolute inset-x-2 bottom-2 flex items-center gap-1.5">
        <span className="flex min-w-0 items-center rounded-md bg-glitch-bg/80 px-2 py-0.5 text-xs font-medium text-glitch-text">
          <span className="truncate">
            {name}
            {isSelf ? ` (${t("voice.you")})` : ""}
          </span>
          <VoiceWave userId={m.userId} size={compact ? "sm" : "md"} className="data-[active]:ml-1.5" />
        </span>
        <StatusBadges m={m} />
      </div>
      {camera && !compact ? (
        <VideoControls video={video} container={box} className="absolute top-2 left-2 z-10 opacity-0 transition-opacity group-hover:opacity-100" />
      ) : null}
      {!isSelf ? <ModMenu m={m} channelId={channelId} name={name} /> : null}
    </li>
  );
}

/** A screen share: a "Watch" card until watched (nothing is downloaded before), then the stream. */
function ScreenTile({
  m,
  isSelf,
  focused,
  compact,
  onFocus,
}: {
  m: VoiceMember;
  isSelf: boolean;
  focused: boolean;
  compact: boolean;
  onFocus: () => void;
}) {
  const t = useT();
  const profile = useVoiceStore((s) => s.profiles[m.userId]);
  const watching = useVoiceStore((s) => s.watching === m.userId);
  const screen = useVideoEntry(m.userId, "screen");
  const [video, setVideo] = useState<HTMLVideoElement | null>(null);
  const [box, setBox] = useState<HTMLElement | null>(null);
  const name = profile?.displayName || "…";
  const showVideo = Boolean(screen) && (isSelf || watching);
  return (
    <li
      ref={setBox}
      className={cn(
        "group relative flex min-h-0 items-center justify-center overflow-hidden rounded-xl border border-glitch-border/70 bg-black",
        compact ? "aspect-video w-44 shrink-0" : focused ? "size-full" : "aspect-video min-h-36",
      )}
    >
      {showVideo && screen ? (
        <>
          <button
            type="button"
            onClick={onFocus}
            aria-label={focused ? t("voice.video.unfocus") : t("voice.video.focusScreen", { name })}
            className="absolute inset-0 z-0 outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:ring-inset"
          />
          <VideoView entry={screen} fit="contain" onVideo={setVideo} className="pointer-events-none absolute inset-0" />
          {!compact ? (
            <VideoControls video={video} container={box} className="absolute top-2 left-2 z-10 opacity-0 transition-opacity group-hover:opacity-100" />
          ) : null}
          {!isSelf && !compact ? (
            <button
              type="button"
              onClick={() => watchScreen(null)}
              className="absolute top-2 right-2 z-10 rounded-md bg-black/60 px-2 py-1 text-xs font-medium text-white opacity-0 outline-none transition-opacity group-hover:opacity-100 hover:bg-black/80 focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-glitch-accent"
            >
              {t("voice.video.stopWatching")}
            </button>
          ) : null}
        </>
      ) : (
        <div className="flex flex-col items-center gap-2 px-3 text-center">
          <UserAvatar name={name} dicebearSeed={profile?.avatarSeed} size={compact ? "sm" : "lg"} />
          {!compact ? <p className="text-sm text-white/90">{t("voice.video.isSharing", { name })}</p> : null}
          {!isSelf ? (
            <Button
              type="button"
              size="sm"
              onClick={() => {
                watchScreen(m.userId);
                onFocus();
              }}
            >
              <Eye className="size-4" aria-hidden />
              {t("voice.video.watch")}
            </Button>
          ) : (
            <Loader2 className="size-4 text-white/70 motion-safe:animate-spin" aria-hidden />
          )}
        </div>
      )}
      <span className="pointer-events-none absolute bottom-2 left-2 flex items-center gap-1.5">
        <span className="rounded bg-glitch-danger px-1.5 py-0.5 text-[10px] font-bold tracking-wide text-white">LIVE</span>
        <span className="truncate rounded-md bg-black/60 px-2 py-0.5 text-xs font-medium text-white">{name}</span>
      </span>
    </li>
  );
}

function RoundButton({
  label,
  onClick,
  tone = "neutral",
  disabled,
  children,
}: {
  label: string;
  onClick: () => void;
  tone?: "neutral" | "off" | "on" | "danger";
  disabled?: boolean;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      aria-label={label}
      title={label}
      className={cn(
        "inline-flex size-12 items-center justify-center rounded-full outline-none transition-colors focus-visible:ring-2 focus-visible:ring-glitch-accent disabled:cursor-not-allowed disabled:opacity-50",
        tone === "danger"
          ? "bg-glitch-danger text-white hover:bg-glitch-danger/85"
          : tone === "off"
            ? "bg-glitch-text text-glitch-bg hover:bg-glitch-text/85"
            : tone === "on"
              ? "bg-glitch-success text-glitch-bg hover:bg-glitch-success/85"
              : "bg-glitch-surface-2 text-glitch-text hover:bg-glitch-surface-2/70",
      )}
    >
      {children}
    </button>
  );
}

/** Camera / screen controls shared by the stage and the dock. */
export function useVideoControls(channelId: string | undefined) {
  const can = useMessagingCan();
  const cameraOn = useVoiceStore((s) => s.cameraOn);
  const screenOn = useVoiceStore((s) => s.screenOn);
  const pending = useVoiceStore((s) => s.videoPending);
  const inRoom = useVoiceStore((s) => s.status === "connected" && s.target?.channelId === channelId);
  return {
    cameraOn,
    screenOn,
    pending,
    canCamera: inRoom && can("STREAM"),
    canScreen: inRoom && can("SHARE_SCREEN") && typeof navigator !== "undefined" && Boolean(navigator.mediaDevices?.getDisplayMedia),
  };
}

/**
 * A voice channel's page: people (camera or avatar), screen shares (watched
 * on demand), focus mode for one stream with the others in a strip, call
 * controls, moderator actions and the channel's text chat toggle.
 */
export function VoiceStage({
  community,
  channel,
  chatOpen,
  chatUnread = 0,
  onToggleChat,
}: {
  community: CommunityWorld;
  channel: ChannelNode;
  chatOpen: boolean;
  chatUnread?: number;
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
  const video = useVideoControls(channel.id);
  const [focus, setFocus] = useState<TileKey | null>(null);
  const [captionsOpen, setCaptionsOpen] = useState(false);
  const [notesOpen, setNotesOpen] = useState(false);

  const limit = channel.userLimit ?? DEFAULT_LIMIT;
  const full = members.length >= limit && !inThisRoom;
  const canConnect = can("CONNECT_VOICE") && channel.state !== "ARCHIVED";

  const onJoin = () => {
    if (justLeft()) return;
    void join({
      channelId: channel.id,
      channelName: channel.name,
      communityId: community.id,
      communitySlug: community.slug,
      communityName: community.name,
    });
  };

  // Tiles: screen shares first (they are what people come to watch), then people.
  type Tile = { key: TileKey; m: VoiceMember; kind: "camera" | "screen" };
  const tiles: Tile[] = [
    ...members.filter((m) => m.screen).map((m) => ({ key: `${m.userId}:screen` as TileKey, m, kind: "screen" as const })),
    ...members.map((m) => ({ key: `${m.userId}:camera` as TileKey, m, kind: "camera" as const })),
  ];
  // A focus whose stream ended falls back to the grid (derived, no effect).
  const focusTile = focus ? tiles.find((x) => x.key === focus) ?? null : null;
  const toggleFocus = (key: TileKey) => setFocus((cur) => (cur === key ? null : key));

  const renderTile = (tile: Tile, opts: { focused: boolean; compact: boolean }) =>
    tile.kind === "screen" ? (
      <ScreenTile
        key={tile.key}
        m={tile.m}
        isSelf={tile.m.userId === selfId}
        focused={opts.focused}
        compact={opts.compact}
        onFocus={() => toggleFocus(tile.key)}
      />
    ) : (
      <PersonTile
        key={tile.key}
        m={tile.m}
        channelId={channel.id}
        isSelf={tile.m.userId === selfId}
        focused={opts.focused}
        compact={opts.compact}
        onFocus={() => toggleFocus(tile.key)}
      />
    );

  return (
    <div className="flex min-h-0 min-w-0 flex-1 flex-col bg-glitch-bg">
      <div className="flex items-center justify-between gap-2 px-4 pt-3">
        <p className="flex items-center gap-1.5 text-xs text-glitch-muted">
          <Users className="size-3.5" aria-hidden />
          {t("voice.capacity", { count: members.length, limit })}
          <VoiceTimer channelId={channel.id} className="ml-2" />
        </p>
        <div className="flex items-center gap-1">
          {focusTile ? (
            <Button type="button" size="sm" variant="ghost" onClick={() => setFocus(null)}>
              <Minimize2 className="size-4" aria-hidden />
              {t("voice.video.grid")}
            </Button>
          ) : null}
          <InterpreterToggle channelId={channel.id} open={captionsOpen} onToggle={() => setCaptionsOpen((o) => !o)} />
          <MeetingNotesToggle channelId={channel.id} open={notesOpen} onToggle={() => setNotesOpen((o) => !o)} />
          <Button
            type="button"
            size="sm"
            variant={chatOpen ? "secondary" : "ghost"}
            onClick={onToggleChat}
            aria-pressed={chatOpen}
            aria-label={chatUnread > 0 ? t("voice.chatUnread", { count: chatUnread }) : undefined}
          >
            <MessageSquareText className="size-4" aria-hidden />
            {t("voice.chat")}
            {chatUnread > 0 ? (
              <span className="ml-0.5 min-w-5 rounded-full bg-glitch-unread px-1.5 py-px text-center text-[11px] font-semibold tabular-nums text-white">
                {chatUnread > 99 ? "99+" : chatUnread}
              </span>
            ) : null}
          </Button>
        </div>
      </div>

      <div className="min-h-0 flex-1 overflow-hidden p-4">
        {members.length === 0 ? (
          <div className="flex h-full min-h-64 flex-col items-center justify-center text-center">
            <span className="mb-4 inline-flex size-16 items-center justify-center rounded-full bg-glitch-surface-2">
              <Volume2 className="size-8 text-glitch-accent" aria-hidden />
            </span>
            <h2 className="font-display text-xl font-semibold text-glitch-text">{channel.name}</h2>
            <p className="mt-2 max-w-sm text-sm text-glitch-muted">{t("voice.emptyBody")}</p>
          </div>
        ) : focusTile ? (
          <div className="flex h-full min-h-0 flex-col gap-3">
            <ul className="min-h-0 flex-1" aria-label={t("voice.video.focused")}>
              {renderTile(focusTile, { focused: true, compact: false })}
            </ul>
            <ul className="flex shrink-0 gap-2 overflow-x-auto pb-1" aria-label={t("voice.inChannel", { count: members.length })}>
              {tiles.filter((x) => x.key !== focusTile.key).map((x) => renderTile(x, { focused: false, compact: true }))}
            </ul>
          </div>
        ) : (
          <ul
            className="grid h-full content-start gap-3 overflow-y-auto [grid-template-columns:repeat(auto-fill,minmax(min(100%,260px),1fr))]"
            aria-label={t("voice.inChannel", { count: members.length })}
          >
            {tiles.map((x) => renderTile(x, { focused: false, compact: false }))}
          </ul>
        )}
      </div>

      <InterpreterPanel
        channelId={channel.id}
        open={captionsOpen}
        onOpen={() => setCaptionsOpen(true)}
        onClose={() => setCaptionsOpen(false)}
      />

      <MeetingNotesPanel channelId={channel.id} open={notesOpen} onOpen={() => setNotesOpen(true)} onClose={() => setNotesOpen(false)} />

      <div className="flex shrink-0 flex-wrap items-center justify-center gap-3 border-t border-glitch-border/60 px-4 py-3">
        {inThisRoom ? (
          <>
            <RoundButton
              label={selfMute || selfDeaf ? t("voice.unmute") : t("voice.mute")}
              onClick={toggleMute}
              tone={selfMute || selfDeaf ? "off" : "neutral"}
            >
              {selfMute || selfDeaf ? <MicOff className="size-5" aria-hidden /> : <Mic className="size-5" aria-hidden />}
            </RoundButton>
            <RoundButton label={selfDeaf ? t("voice.undeafen") : t("voice.deafen")} onClick={toggleDeaf} tone={selfDeaf ? "off" : "neutral"}>
              {selfDeaf ? <HeadphoneOff className="size-5" aria-hidden /> : <Headphones className="size-5" aria-hidden />}
            </RoundButton>
            <RoundButton
              label={video.canCamera ? (video.cameraOn ? t("voice.cameraOff") : t("voice.cameraOn")) : t("voice.noCameraPermission")}
              onClick={() => void toggleCamera()}
              tone={video.cameraOn ? "on" : "neutral"}
              disabled={!video.canCamera || video.pending !== null}
            >
              {video.pending === "camera" ? (
                <Loader2 className="size-5 motion-safe:animate-spin" aria-hidden />
              ) : video.cameraOn ? (
                <Video className="size-5" aria-hidden />
              ) : (
                <VideoOff className="size-5" aria-hidden />
              )}
            </RoundButton>
            <RoundButton
              label={video.canScreen ? (video.screenOn ? t("voice.screenOff") : t("voice.screenOn")) : t("voice.noScreenPermission")}
              onClick={() => void toggleScreenShare()}
              tone={video.screenOn ? "on" : "neutral"}
              disabled={!video.canScreen || video.pending !== null}
            >
              {video.pending === "screen" ? (
                <Loader2 className="size-5 motion-safe:animate-spin" aria-hidden />
              ) : video.screenOn ? (
                <MonitorOff className="size-5" aria-hidden />
              ) : (
                <MonitorUp className="size-5" aria-hidden />
              )}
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
          <div className="flex flex-col items-center gap-1">
            {/* The server decides (ROOM_FULL): the count here can lag a limit change by a moment. */}
            <Button type="button" onClick={onJoin} disabled={joining} className="min-w-40">
              {joining ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <Volume2 className="size-4" aria-hidden />}
              {t("voice.join")}
            </Button>
            {full ? <p className="text-xs text-glitch-warning">{t("voice.full")}</p> : null}
          </div>
        )}
      </div>
    </div>
  );
}
