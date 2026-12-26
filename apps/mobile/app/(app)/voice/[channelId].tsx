/**
 * Voice channel (GL-ADR-032) on the phone: join through the BFF (Media
 * Control admits the user and returns a LiveKit token), then audio only.
 * Mute goes to the room and to /voice/state so the web roster shows it.
 * Leaving the screen leaves the room; a dropped connection shows "left" with
 * a rejoin button, the same state the web uses.
 */
import { registerGlobals, AudioSession } from "@livekit/react-native";
import { Ionicons } from "@expo/vector-icons";
import * as Crypto from "expo-crypto";
import { Stack, useIsFocused, useLocalSearchParams } from "expo-router";
import { Room, RoomEvent, type Participant } from "livekit-client";
import { useCallback, useEffect, useRef, useState } from "react";
import { FlatList, PermissionsAndroid, Platform, Pressable, StyleSheet, Text, View } from "react-native";
import type { ProfilesWire } from "@glitch/client/messaging/wire";
import { Avatar } from "@/components/avatar";
import { DecoratedAvatar } from "@/components/decorated-avatar";
import { VoiceJoinBurst } from "@/components/fx-host";
import { Body, Button, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { api, ApiError } from "@/lib/api";
import { onVoiceJoined } from "@/lib/fx";
import { useAuth } from "@/lib/session";
import { colors, fonts, radius, space } from "@/theme";

registerGlobals();

type Wire = { user_id: string; state: string; self_mute: boolean; server_mute: boolean };
type JoinResponse = {
  url: string;
  token: string;
  can_speak: boolean;
  user_limit: number;
  me: Wire;
  roster: Wire[];
  profiles?: ProfilesWire;
};
type Status = "connecting" | "connected" | "left" | "full" | "denied" | "failed";
type Member = { id: string; speaking: boolean; muted: boolean };

const GW = "/api/gw/media/v1/voice";

/** LiveKit identities are `u:<uuid>:f:<fence>` (lib/voice/roster.ts on the web). */
function userIdOf(identity: string): string | null {
  const m = /^u:([0-9a-f-]{36}):f:\d+$/i.exec(identity);
  return m ? m[1]! : null;
}

async function micAllowed(): Promise<boolean> {
  if (Platform.OS !== "android") return true;
  const r = await PermissionsAndroid.request(PermissionsAndroid.PERMISSIONS.RECORD_AUDIO);
  return r === PermissionsAndroid.RESULTS.GRANTED;
}

export default function Voice() {
  const { channelId, title } = useLocalSearchParams<{ channelId: string; title?: string }>();
  const me = useAuth((s) => s.user);
  const focused = useIsFocused();
  const [status, setStatus] = useState<Status>("connecting");
  const [canSpeak, setCanSpeak] = useState(false);
  const [noMic, setNoMic] = useState(false);
  const [muted, setMuted] = useState(false);
  const [speaker, setSpeaker] = useState(true);
  const [members, setMembers] = useState<Member[]>([]);
  const [profiles, setProfiles] = useState<ProfilesWire>({});
  const [attempt, setAttempt] = useState(0);
  const room = useRef<Room | null>(null);

  const refresh = useCallback((r: Room) => {
    const all: Participant[] = [r.localParticipant, ...r.remoteParticipants.values()];
    const out: Member[] = [];
    for (const p of all) {
      const id = userIdOf(p.identity);
      if (id) out.push({ id, speaking: p.isSpeaking, muted: !p.isMicrophoneEnabled });
    }
    setMembers(out);
  }, []);

  useEffect(() => {
    let cancelled = false;
    let joined = false;
    const r = new Room({ adaptiveStream: false, dynacast: false });
    room.current = r;

    const update = () => refresh(r);
    r.on(RoomEvent.ParticipantConnected, update)
      .on(RoomEvent.ParticipantDisconnected, update)
      .on(RoomEvent.ActiveSpeakersChanged, update)
      .on(RoomEvent.TrackMuted, update)
      .on(RoomEvent.TrackUnmuted, update)
      .on(RoomEvent.LocalTrackPublished, update)
      .on(RoomEvent.Reconnecting, () => !cancelled && setStatus("connecting"))
      .on(RoomEvent.Reconnected, () => !cancelled && setStatus("connected"))
      .on(RoomEvent.Disconnected, () => {
        if (!cancelled) setStatus("left");
      });

    (async () => {
      try {
        const res = await api<JoinResponse>("POST", `/api/bff/voice/join/${encodeURIComponent(channelId)}`, {
          body: { idempotency_key: Crypto.randomUUID(), display_name: me?.handle ?? "" },
        });
        joined = true;
        if (cancelled) return;
        setProfiles(res.profiles ?? {});
        setCanSpeak(res.can_speak);
        await AudioSession.configureAudio({
          android: { preferredOutputList: ["speaker"], audioTypeOptions: { manageAudioFocus: true, audioMode: "inCommunication", audioFocusMode: "gain", audioStreamType: "voiceCall", audioAttributesUsageType: "voiceCommunication", audioAttributesContentType: "speech" } },
        });
        await AudioSession.startAudioSession();
        await r.connect(res.url, res.token, { autoSubscribe: true });
        if (cancelled) return;
        if (res.can_speak) {
          if (await micAllowed()) await r.localParticipant.setMicrophoneEnabled(true);
          else {
            setNoMic(true);
            setMuted(true);
          }
        }
        setStatus("connected");
        refresh(r);
        onVoiceJoined(channelId);
      } catch (err) {
        if (cancelled) return;
        if (err instanceof ApiError) {
          if (err.code === "ROOM_FULL") setStatus("full");
          else if (err.status === 403 || err.status === 404 || err.code === "VOICE_FORBIDDEN") setStatus("denied");
          else setStatus("failed");
        } else setStatus("failed");
      }
    })();

    return () => {
      cancelled = true;
      r.removeAllListeners();
      void r.disconnect();
      void AudioSession.stopAudioSession();
      if (joined) void api("POST", `${GW}/leave`, { body: {} }).catch(() => undefined);
      room.current = null;
    };
  }, [channelId, attempt, me?.handle, refresh]);

  const toggleMute = async () => {
    const r = room.current;
    if (!r || !canSpeak) return;
    if (noMic) {
      if (!(await micAllowed())) return;
      setNoMic(false);
    }
    const next = !muted;
    setMuted(next);
    await r.localParticipant.setMicrophoneEnabled(!next).catch(() => undefined);
    void api("POST", `${GW}/state`, { body: { self_mute: next, self_deaf: false } }).catch(() => undefined);
    refresh(r);
  };

  const toggleSpeaker = async () => {
    const next = !speaker;
    setSpeaker(next);
    await AudioSession.selectAudioOutput(next ? "speaker" : "earpiece").catch(() => undefined);
  };

  const leave = () => {
    const r = room.current;
    if (r) void r.disconnect();
  };

  const header = <Stack.Screen options={{ title: title ? `🔊 ${title}` : t("voice.connected") }} />;

  if (status !== "connecting" && status !== "connected") {
    const msg = status === "full" ? t("voice.full") : status === "left" ? t("voice.left") : status === "denied" ? t("voice.denied") : t("voice.failed");
    return (
      <View style={[styles.flex, styles.center]}>
        {header}
        <Body style={styles.centerText}>{msg}</Body>
        {status !== "denied" ? <Button label={t("voice.rejoin")} onPress={() => {
              setStatus("connecting");
              setAttempt((a) => a + 1);
            }} /> : null}
      </View>
    );
  }

  return (
    <View style={styles.flex}>
      {header}
      <View style={styles.top}>
        <Muted>{status === "connecting" ? t("voice.connecting") : t("voice.people", { count: members.length })}</Muted>
        {!canSpeak && status === "connected" ? <Muted>{t("voice.listenOnly")}</Muted> : null}
        {noMic ? <Muted style={{ color: colors.warning }}>{t("voice.noMic")}</Muted> : null}
      </View>
      <FlatList
        data={members}
        keyExtractor={(m) => m.id}
        numColumns={3}
        contentContainerStyle={styles.grid}
        renderItem={({ item }) => {
          const p = profiles[item.id];
          const name = p?.displayName ?? (item.id === me?.id ? (me?.handle ?? "") : "…");
          return (
            <View style={styles.tile}>
              <View style={[styles.ring, item.speaking && styles.speaking]}>
                <DecoratedAvatar userId={item.id} size={64} animate={focused}>
                  <Avatar name={name} seed={p?.avatarSeed} size={64} />
                </DecoratedAvatar>
                <VoiceJoinBurst userId={item.id} channelId={channelId} size={64} />
              </View>
              <Text style={styles.tileName} numberOfLines={1}>
                {item.muted ? "🔇 " : ""}
                {name}
              </Text>
            </View>
          );
        }}
      />
      <View style={styles.controls}>
        <Control
          icon={muted ? "mic-off" : "mic"}
          label={muted ? t("voice.unmute") : t("voice.mute")}
          onPress={() => void toggleMute()}
          disabled={!canSpeak || status !== "connected"}
          active={!muted && canSpeak}
        />
        <Control
          icon={speaker ? "volume-high" : "call"}
          label={speaker ? t("voice.speaker") : t("voice.earpiece")}
          onPress={() => void toggleSpeaker()}
          active={speaker}
        />
        <Control icon="exit-outline" label={t("voice.leave")} onPress={leave} danger />
      </View>
    </View>
  );
}

function Control({
  icon,
  label,
  onPress,
  disabled,
  active,
  danger,
}: {
  icon: keyof typeof Ionicons.glyphMap;
  label: string;
  onPress: () => void;
  disabled?: boolean;
  active?: boolean;
  danger?: boolean;
}) {
  return (
    <Pressable
      onPress={disabled ? undefined : onPress}
      style={[styles.control, active && styles.controlOn, danger && styles.controlDanger, disabled && styles.disabled]}
      accessibilityRole="button"
      accessibilityLabel={label}
      accessibilityState={{ disabled: !!disabled }}
    >
      <Ionicons name={icon} size={24} color={colors.text} />
      <Text style={styles.controlText}>{label}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  flex: { flex: 1, backgroundColor: colors.bg },
  center: { alignItems: "center", justifyContent: "center", gap: space.lg, padding: space.xl },
  centerText: { textAlign: "center" },
  top: { padding: space.lg, gap: space.xs },
  grid: { paddingHorizontal: space.md },
  tile: { flex: 1 / 3, alignItems: "center", paddingVertical: space.md, gap: space.xs },
  ring: { borderRadius: 40, borderWidth: 3, borderColor: "transparent", padding: 2 },
  speaking: { borderColor: colors.success },
  tileName: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 13, maxWidth: 100 },
  controls: {
    flexDirection: "row",
    justifyContent: "space-around",
    padding: space.lg,
    borderTopWidth: StyleSheet.hairlineWidth,
    borderTopColor: colors.border,
  },
  control: { alignItems: "center", gap: 4, minWidth: 80, paddingVertical: space.sm, borderRadius: radius.md, backgroundColor: colors.surface },
  controlOn: { backgroundColor: colors.surface2 },
  controlDanger: { backgroundColor: "#4a1d24" },
  disabled: { opacity: 0.4 },
  controlText: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 12 },
});
