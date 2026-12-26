/**
 * Go live from the phone: set up (title, audience, gifts), then the studio
 * (camera preview, flip, mic, go live, end, chat and gifts over the preview).
 * Vertical only: the app is portrait, and gifts are for vertical lives.
 * While on air a foreground service (modules/live-foreground) keeps the
 * camera and mic running when the app leaves the screen; it is started while
 * the studio is visible, as Android requires for camera services.
 */
import { Ionicons } from "@expo/vector-icons";
import type { ChatLine } from "@glitch/client/live/chat";
import { AudioSession, registerGlobals, VideoTrack, type VideoTrackProps } from "@livekit/react-native";
import { useKeepAwake } from "expo-keep-awake";
import { router, Stack, useLocalSearchParams } from "expo-router";
import { LocalVideoTrack, Room, RoomEvent, Track } from "livekit-client";
import { memo, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, BackHandler, FlatList, PermissionsAndroid, Pressable, StyleSheet, Switch, Text, TextInput, useWindowDimensions, View } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Choice } from "@/components/choice";
import { Field, FormError, FormScreen } from "@/components/form";
import { GiftOverlay, pickName } from "@/components/live/gift-overlay";
import { GoalBar } from "@/components/live/goal-bar";
import { HostPanel } from "@/components/live/host-panel";
import { openLineActions } from "@/components/live/line-actions";
import { Button, Loading, Muted } from "@/components/ui";
import { t } from "@/i18n";
import { ApiError } from "@/lib/api";
import { liveForegroundAvailable, startLiveForeground, stopLiveForeground } from "@/lib/live-foreground";
import { liveKeys, useGifts, useLiveLane, useLiveNames, type ProfileRef } from "@/lib/live";
import { modKeys, useLiveBoard, useModeration } from "@/lib/live-mod";
import { audiencesFor, liveHost, onAir, TERMINAL, useHostBroadcast, type LiveAudience, type LiveOrigin } from "@/lib/live-host";
import { queryClient } from "@/lib/query";
import { useAuth } from "@/lib/session";
import { colors, fonts, radius, space } from "@/theme";

registerGlobals();

const ERRORS: Record<string, string> = {
  forbidden: "golive.errors.forbidden",
  host_busy: "golive.errors.busy",
  stage_empty: "golive.errors.stageEmpty",
  capacity: "golive.errors.capacity",
  conflict: "golive.errors.conflict",
  inactive: "golive.errors.forbidden",
};
const errorText = (err: unknown) => t((err instanceof ApiError && ERRORS[err.code]) || "golive.errors.generic");

export default function GoLive() {
  const { community, channel, id: initial } = useLocalSearchParams<{ community?: string; channel?: string; id?: string }>();
  const [id, setId] = useState<string | null>(initial ?? null);
  return id ? <Studio id={id} /> : <Setup community={community} channel={channel} onCreated={setId} />;
}

function Setup({ community, channel, onCreated }: { community?: string; channel?: string; onCreated: (id: string) => void }) {
  const origin: LiveOrigin = channel ? "CHANNEL" : community ? "COMMUNITY" : "PERSONAL";
  const audiences = audiencesFor(origin);
  const [title, setTitle] = useState("");
  const [audience, setAudience] = useState<LiveAudience>(audiences[0]!);
  const [discoverable, setDiscoverable] = useState(true);
  const [gifts, setGifts] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const create = async () => {
    setBusy(true);
    setError(null);
    try {
      const b = await liveHost.create({
        origin_type: origin,
        community_id: origin === "COMMUNITY" ? community : undefined,
        channel_id: channel,
        title: title.trim(),
        audience,
        discoverable: audience === "PUBLIC" && discoverable,
        orientation: "PORTRAIT",
        gifts_enabled: gifts,
      });
      onCreated(b.id);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <FormScreen top={false}>
      <Stack.Screen options={{ title: t("golive.title") }} />
      <Field label={t("golive.liveTitle")} value={title} onChangeText={setTitle} maxLength={140} placeholder={t("golive.titlePlaceholder")} autoFocus />
      <Text style={styles.label}>{t("golive.audience")}</Text>
      <Choice value={audience} onChange={setAudience} options={audiences.map((a) => ({ value: a, label: t(`golive.audiences.${a}`) }))} />
      {audience === "PUBLIC" ? <Toggle label={t("golive.discoverable")} value={discoverable} onChange={setDiscoverable} /> : null}
      <Toggle label={t("golive.gifts")} value={gifts} onChange={setGifts} />
      <Muted style={styles.hint}>{t(liveForegroundAvailable ? "golive.hintBackground" : "golive.hint")}</Muted>
      <FormError text={error} />
      <Button label={busy ? t("common.loading") : t("golive.next")} onPress={() => void create()} disabled={!title.trim() || busy} />
    </FormScreen>
  );
}

function Toggle({ label, value, onChange }: { label: string; value: boolean; onChange: (v: boolean) => void }) {
  return (
    <View style={styles.toggle}>
      <Text style={styles.toggleLabel}>{label}</Text>
      <Switch value={value} onValueChange={onChange} trackColor={{ true: colors.accent, false: colors.border }} accessibilityLabel={label} />
    </View>
  );
}

type TrackRef = NonNullable<VideoTrackProps["trackRef"]>;
type Seat = "joining" | "ready" | "denied" | "failed";

async function mediaAllowed(): Promise<boolean> {
  const r = await PermissionsAndroid.requestMultiple([PermissionsAndroid.PERMISSIONS.CAMERA, PermissionsAndroid.PERMISSIONS.RECORD_AUDIO]);
  return r[PermissionsAndroid.PERMISSIONS.CAMERA] === "granted" && r[PermissionsAndroid.PERMISSIONS.RECORD_AUDIO] === "granted";
}

function Studio({ id }: { id: string }) {
  useKeepAwake();
  const insets = useSafeAreaInsets();
  const { width, height } = useWindowDimensions();
  const me = useAuth((s) => s.user);
  const q = useHostBroadcast(id);
  const b = q.data?.broadcast;
  const state = b?.state;
  const room = useRef<Room | null>(null);
  const [seat, setSeat] = useState<Seat>("joining");
  const [trackRef, setTrackRef] = useState<TrackRef | undefined>(undefined);
  const [front, setFront] = useState(true);
  const [micOn, setMicOn] = useState(true);
  const [camOn, setCamOn] = useState(true);
  const [busy, setBusy] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const [panel, setPanel] = useState(false);

  // Take the stage seat and publish camera + mic.
  useEffect(() => {
    let cancelled = false;
    const r = new Room({ adaptiveStream: false, dynacast: true });
    room.current = r;
    const refresh = () => {
      const pub = r.localParticipant.getTrackPublication(Track.Source.Camera);
      setTrackRef(pub?.track ? ({ participant: r.localParticipant, publication: pub, source: Track.Source.Camera } as unknown as TrackRef) : undefined);
    };
    r.on(RoomEvent.LocalTrackPublished, refresh).on(RoomEvent.LocalTrackUnpublished, refresh).on(RoomEvent.Disconnected, () => !cancelled && setSeat("failed"));
    (async () => {
      try {
        if (!(await mediaAllowed())) {
          if (!cancelled) setSeat("denied");
          return;
        }
        const s = await liveHost.stage(id, me?.handle ?? "");
        if (cancelled) return;
        await AudioSession.configureAudio({
          android: { preferredOutputList: ["speaker"], audioTypeOptions: { manageAudioFocus: true, audioMode: "normal", audioFocusMode: "gain", audioStreamType: "music", audioAttributesUsageType: "media", audioAttributesContentType: "music" } },
        });
        await AudioSession.startAudioSession();
        await r.connect(s.url, s.token);
        if (cancelled) return;
        await r.localParticipant.setCameraEnabled(true, { facingMode: "user", resolution: { width: 720, height: 1280, frameRate: 30 } });
        await r.localParticipant.setMicrophoneEnabled(true);
        refresh();
        setSeat("ready");
      } catch {
        if (!cancelled) setSeat("failed");
      }
    })();
    return () => {
      cancelled = true;
      r.removeAllListeners();
      void r.disconnect();
      void AudioSession.stopAudioSession();
      room.current = null;
    };
  }, [id, me?.handle, attempt]);

  // The live is over: leave the stage.
  useEffect(() => {
    if (state && TERMINAL.has(state)) void room.current?.disconnect();
  }, [state]);

  // On air: keep capturing when the app goes to the background.
  const airing = onAir(state);
  const liveTitle = q.data?.broadcast.title ?? "";
  useEffect(() => {
    if (!airing) return;
    startLiveForeground(t("golive.notifTitle"), liveTitle);
    return () => stopLiveForeground();
  }, [airing, liveTitle]);

  const flip = async () => {
    const track = room.current?.localParticipant.getTrackPublication(Track.Source.Camera)?.track;
    if (!(track instanceof LocalVideoTrack)) return;
    const next = !front;
    await track.restartTrack({ facingMode: next ? "user" : "environment" }).catch(() => undefined);
    setFront(next);
  };
  const toggleMic = async () => {
    const next = !micOn;
    await room.current?.localParticipant.setMicrophoneEnabled(next).catch(() => undefined);
    setMicOn(next);
  };
  const toggleCam = async () => {
    const next = !camOn;
    await room.current?.localParticipant.setCameraEnabled(next).catch(() => undefined);
    setCamOn(next);
  };

  const refetch = () => void queryClient.invalidateQueries({ queryKey: liveKeys.one(id) });
  const goLive = async () => {
    if (!b) return;
    setBusy(true);
    try {
      await liveHost.start(b);
    } catch (err) {
      Alert.alert(t("golive.startFailed"), errorText(err));
    } finally {
      setBusy(false);
      refetch();
    }
  };
  const end = () =>
    Alert.alert(t("golive.endConfirm"), "", [
      { text: t("common.cancel"), style: "cancel" },
      {
        text: t("golive.end"),
        style: "destructive",
        onPress: () => {
          setBusy(true);
          void liveHost
            .end(id)
            .catch((err) => Alert.alert(errorText(err)))
            .finally(() => {
              setBusy(false);
              refetch();
            });
        },
      },
    ]);

  // On air, Android's back button asks to end instead of dropping the stream.
  const liveNow = onAir(state);
  useEffect(() => {
    if (!liveNow) return;
    const sub = BackHandler.addEventListener("hardwareBackPress", () => {
      end();
      return true;
    });
    return () => sub.remove();
  });

  if (q.isPending) return <Loading />;
  if (!b) return <Loading />;
  const terminal = TERMINAL.has(b.state);
  const live = onAir(b.state);
  const box = { width, height };

  return (
    <View style={styles.stage}>
      <Stack.Screen options={{ headerShown: false }} />
      {trackRef && camOn && !terminal ? (
        <VideoTrack trackRef={trackRef} style={StyleSheet.absoluteFill} objectFit="cover" mirror={front} />
      ) : (
        <View style={[StyleSheet.absoluteFill, styles.dark]}>
          {seat === "joining" && !terminal ? <Loading /> : null}
          {!camOn && !terminal ? <Ionicons name="videocam-off" size={42} color="rgba(255,255,255,0.6)" /> : null}
        </View>
      )}

      {/* Top bar: state, viewers, close. */}
      <View style={[styles.top, { paddingTop: insets.top + space.sm }]}>
        <View style={[styles.pill, live && styles.pillLive]}>
          <Text style={styles.pillText}>{t(`golive.states.${b.state}`)}</Text>
        </View>
        {live ? (
          <View style={styles.pill}>
            <Ionicons name="eye" size={12} color="#fff" />
            <Text style={styles.pillText}>{b.viewers}</Text>
          </View>
        ) : null}
        <View style={styles.flex} />
        <Pressable
          onPress={() => (live ? end() : router.back())}
          hitSlop={10}
          style={styles.round}
          accessibilityRole="button"
          accessibilityLabel={live ? t("golive.end") : t("common.close")}
        >
          <Ionicons name="close" size={22} color="#fff" />
        </Pressable>
      </View>

      {live ? <HostLane id={id} box={box} bottom={insets.bottom} top={insets.top + 56} me={me?.id} giftsOn={b.gifts_enabled} /> : null}
      <HostPanel broadcastId={id} open={panel} onClose={() => setPanel(false)} giftsOn={b.gifts_enabled} />

      {/* Status and main actions. */}
      <View style={[styles.bottom, { paddingBottom: insets.bottom + space.lg }]}>
        {seat === "denied" ? <Text style={styles.status}>{t("golive.permission")}</Text> : null}
        {seat === "failed" && !terminal ? (
          <>
            <Text style={styles.status}>{t("golive.seatFailed")}</Text>
            <Button label={t("common.retry")} onPress={() => { setSeat("joining"); setAttempt((a) => a + 1); }} />
          </>
        ) : null}
        {b.state === "STARTING" ? <Text style={styles.status}>{t("golive.starting")}</Text> : null}
        {b.state === "FAILED" ? <Text style={styles.status}>{t("golive.failed")}</Text> : null}
        {b.state === "ENDED" || b.state === "CANCELLED" ? <Text style={styles.status}>{t("golive.ended")}</Text> : null}
        {!terminal ? (
          <View style={styles.controls}>
            <Control icon={micOn ? "mic" : "mic-off"} label={t("golive.mic")} onPress={() => void toggleMic()} off={!micOn} />
            <Control icon={camOn ? "videocam" : "videocam-off"} label={t("golive.camera")} onPress={() => void toggleCam()} off={!camOn} />
            <Control icon="camera-reverse" label={t("golive.flip")} onPress={() => void flip()} />
            {live ? <Control icon="shield-checkmark" label={t("golive.panel")} onPress={() => setPanel(true)} /> : null}
          </View>
        ) : null}
        {b.state === "DRAFT" ? (
          <Button label={busy ? t("common.loading") : t("golive.goLive")} onPress={() => void goLive()} disabled={seat !== "ready" || busy} />
        ) : null}
        {terminal ? <Button label={t("common.close")} variant="secondary" onPress={() => router.back()} /> : null}
      </View>
    </View>
  );
}

function Control({ icon, label, onPress, off }: { icon: keyof typeof Ionicons.glyphMap; label: string; onPress: () => void; off?: boolean }) {
  return (
    <Pressable onPress={onPress} style={[styles.control, off && styles.controlOff]} accessibilityRole="button" accessibilityLabel={label} hitSlop={6}>
      <Ionicons name={icon} size={22} color="#fff" />
    </Pressable>
  );
}

const HostLine = memo(function HostLine({ line, who, onLong }: { line: ChatLine; who?: ProfileRef; onLong: (line: ChatLine, name: string) => void }) {
  const name = who?.displayName ?? t("fx.someone");
  return (
    <Text style={styles.line} onLongPress={() => onLong(line, name)} suppressHighlighting>
      <Text style={[styles.author, line.role === "MODERATOR" && styles.modAuthor]}>{name}</Text> {line.gift ? `🎁 ×${line.gift.quantity}` : line.text}
    </Text>
  );
});

/** Chat, reactions and gifts over the camera while on air; the host can reply. */
function HostLane({ id, box, bottom, top, me, giftsOn }: { id: string; box: { width: number; height: number }; bottom: number; top: number; me?: string; giftsOn: boolean }) {
  const lane = useLiveLane(id);
  const board = useLiveBoard(id, giftsOn);
  const gifts = useGifts(giftsOn);
  const mods = useModeration(id);
  const giftName = useCallback((sku: string) => pickName(gifts.data?.items.find((g) => g.sku === sku)?.name) || sku, [gifts.data]);
  // A gift moves the goal: refresh it now instead of at the next poll.
  const giftCount = lane.gifts.length;
  useEffect(() => {
    if (giftCount) void queryClient.invalidateQueries({ queryKey: modKeys.board(id) });
  }, [giftCount, id]);
  const onLong = useCallback(
    (line: ChatLine, name: string) =>
      openLineActions({ broadcastId: id, line, name, role: lane.role || "HOST", isMod: mods.data?.moderators.includes(line.user_id), remove: lane.remove, me }),
    [id, lane.role, lane.remove, mods.data, me],
  );
  const ids = useMemo(() => [...lane.lines.map((l) => l.user_id), ...lane.gifts.map((g) => g.sender_id)], [lane.lines, lane.gifts]);
  const names = useLiveNames(ids);
  const lines = useMemo(() => lane.lines.slice(-30).reverse(), [lane.lines]);
  const [text, setText] = useState("");
  const send = useCallback(() => {
    const msg = text.trim();
    if (msg && lane.sendChat(msg)) setText("");
  }, [text, lane]);
  return (
    <>
      {board.data?.goal ? (
        <View style={[styles.goal, { top }]} pointerEvents="none">
          <GoalBar goal={board.data.goal} giftName={giftName} />
        </View>
      ) : null}
      <View style={StyleSheet.absoluteFill} pointerEvents="none">
        <GiftOverlay gifts={lane.gifts} bursts={lane.bursts} names={names.data} box={box} onGiftDone={lane.dropGift} allowSound={false} controls={false} />
      </View>
      <View style={[styles.chat, { bottom: bottom + 150 }]} pointerEvents="box-none">
        <FlatList
          data={lines}
          inverted
          keyExtractor={(l) => l.id}
          renderItem={({ item }) => <HostLine line={item} who={names.data?.[item.user_id]} onLong={onLong} />}
          contentContainerStyle={styles.chatContent}
        />
        <TextInput
          style={styles.input}
          value={text}
          onChangeText={setText}
          placeholder={t("live.chatPlaceholder")}
          placeholderTextColor="rgba(255,255,255,0.6)"
          onSubmitEditing={send}
          returnKeyType="send"
          maxLength={300}
          editable={lane.online}
        />
      </View>
    </>
  );
}

const shadow = { textShadowColor: "rgba(0,0,0,0.8)", textShadowRadius: 3, textShadowOffset: { width: 0, height: 1 } };

const styles = StyleSheet.create({
  flex: { flex: 1 },
  label: { color: colors.muted, fontFamily: fonts.bodyMedium, fontSize: 13, marginTop: space.md },
  hint: { marginTop: space.sm, fontSize: 12 },
  toggle: { flexDirection: "row", alignItems: "center", justifyContent: "space-between", marginTop: space.md },
  toggleLabel: { color: colors.text, fontFamily: fonts.bodyMedium, fontSize: 15, flex: 1 },
  stage: { flex: 1, backgroundColor: "#000" },
  dark: { alignItems: "center", justifyContent: "center", backgroundColor: "#000" },
  top: { position: "absolute", left: 0, right: 0, top: 0, flexDirection: "row", alignItems: "center", gap: space.sm, paddingHorizontal: space.lg },
  pill: { flexDirection: "row", alignItems: "center", gap: 4, backgroundColor: "rgba(0,0,0,0.5)", borderRadius: radius.pill, paddingHorizontal: 10, paddingVertical: 4 },
  pillLive: { backgroundColor: "#e11d48" },
  pillText: { color: "#fff", fontFamily: fonts.bodyBold, fontSize: 12 },
  round: { width: 36, height: 36, borderRadius: 18, backgroundColor: "rgba(0,0,0,0.45)", alignItems: "center", justifyContent: "center" },
  bottom: { position: "absolute", left: 0, right: 0, bottom: 0, paddingHorizontal: space.lg, gap: space.md },
  status: { color: "#fff", fontFamily: fonts.bodyMedium, fontSize: 14, textAlign: "center", ...shadow },
  controls: { flexDirection: "row", justifyContent: "center", gap: space.lg },
  control: { width: 50, height: 50, borderRadius: 25, backgroundColor: "rgba(0,0,0,0.5)", alignItems: "center", justifyContent: "center" },
  controlOff: { backgroundColor: "rgba(225,29,72,0.8)" },
  chat: { position: "absolute", left: space.md, width: "72%", maxHeight: 280, gap: space.sm },
  chatContent: { gap: 4 },
  line: { color: "#fff", fontFamily: fonts.body, fontSize: 14, lineHeight: 19, ...shadow },
  author: { fontFamily: fonts.bodyBold, color: "#a5d8ff" },
  modAuthor: { color: "#6ee7b7" },
  goal: { position: "absolute", left: space.lg },
  input: { color: "#fff", fontFamily: fonts.body, backgroundColor: "rgba(0,0,0,0.45)", borderRadius: radius.pill, paddingHorizontal: space.md, paddingVertical: 8 },
});
