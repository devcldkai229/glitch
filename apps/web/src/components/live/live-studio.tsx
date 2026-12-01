"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { Camera, Loader2, MonitorUp, Radio, Square } from "lucide-react";
import type { Room } from "livekit-client";
import { toast } from "sonner";

import { EmptyState, ErrorState, PageSkeleton } from "@/components/common/states";
import { GoalEditor } from "@/components/live/engagement";
import { LegendaryBanner } from "@/components/live/legendary-banner";
import { LiveChat, type LaneFrame } from "@/components/live/live-chat";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { ONBOARDING_TOPICS } from "@/data/onboarding/topics";
import { useShell } from "@/hooks/bff/use-shell";
import { joinStage, useBroadcast, useCreateBroadcast, useEndBroadcast, useLiveAction, useStartBroadcast } from "@/hooks/live/use-live";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { audiencesForLive, liveStage, watchable, type LiveAudience, type LiveOrigin } from "@/lib/live/types";
import { cn } from "@/lib/utils";

const SELECT =
  "h-9 w-full rounded-lg border border-glitch-border bg-glitch-surface px-2.5 text-sm text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent";

function CreateForm() {
  const t = useT();
  const router = useRouter();
  const params = useSearchParams();
  const create = useCreateBroadcast();
  const community = params.get("community") ?? undefined;
  const channel = params.get("channel") ?? undefined;
  const origin: LiveOrigin = channel ? "CHANNEL" : community ? "COMMUNITY" : "PERSONAL";
  const audiences = audiencesForLive(origin);
  const [title, setTitle] = useState("");
  const [audience, setAudience] = useState<LiveAudience>(audiences[0]);
  const [orientation, setOrientation] = useState<"LANDSCAPE" | "PORTRAIT">("PORTRAIT");
  const [discoverable, setDiscoverable] = useState(true);
  const [gifts, setGifts] = useState(true);
  const [topic, setTopic] = useState("");
  return (
    <form
      className="space-y-4 rounded-2xl border border-glitch-border bg-glitch-surface p-5"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate(
          {
            origin_type: origin,
            community_id: origin === "COMMUNITY" ? community : undefined,
            channel_id: channel,
            title: title.trim(),
            audience,
            discoverable: audience === "PUBLIC" && discoverable,
            orientation,
            // Gifts are for vertical lives only (Broadcast Control enforces it too).
            gifts_enabled: orientation === "PORTRAIT" && gifts,
            topic_key: topic || undefined,
          },
          {
            onSuccess: (b) => router.replace(`/app/live/studio?id=${b.id}`),
            onError: (err) => toast.error(t("live.form.createFailed"), { description: err instanceof BffError ? err.message : undefined }),
          },
        );
      }}
    >
      <div className="space-y-1.5">
        <Label htmlFor="live-title">{t("live.form.title")}</Label>
        <Input id="live-title" value={title} maxLength={140} placeholder={t("live.form.titlePlaceholder")} onChange={(e) => setTitle(e.target.value)} />
      </div>
      <div className="space-y-1.5">
        <Label htmlFor="live-topic">{t("live.form.topic")}</Label>
        <select id="live-topic" className={SELECT} value={topic} onChange={(e) => setTopic(e.target.value)} data-testid="live-topic-select">
          <option value="">{t("live.form.topicNone")}</option>
          {ONBOARDING_TOPICS.map((x) => (
            <option key={x.key} value={x.key}>
              {t(`topics.labels.${x.key}`)}
            </option>
          ))}
        </select>
        <p className="text-xs text-glitch-muted">{t("live.form.topicHint")}</p>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor="live-audience">{t("live.form.audience")}</Label>
          <select id="live-audience" className={SELECT} value={audience} onChange={(e) => setAudience(e.target.value as LiveAudience)}>
            {audiences.map((a) => (
              <option key={a} value={a}>
                {t(`live.audience.${a}`)}
              </option>
            ))}
          </select>
        </div>
        <div className="space-y-1.5">
          <Label htmlFor="live-orientation">{t("live.form.orientation")}</Label>
          <select id="live-orientation" className={SELECT} value={orientation} onChange={(e) => setOrientation(e.target.value as "LANDSCAPE" | "PORTRAIT")}>
            <option value="LANDSCAPE">{t("live.form.LANDSCAPE")}</option>
            <option value="PORTRAIT">{t("live.form.PORTRAIT")}</option>
          </select>
        </div>
      </div>
      {audience === "PUBLIC" ? (
        <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
          {t("live.form.discoverable")}
          <Switch checked={discoverable} onCheckedChange={setDiscoverable} />
        </label>
      ) : null}
      {orientation === "PORTRAIT" ? (
        <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
          {t("live.form.gifts")}
          <Switch checked={gifts} onCheckedChange={setGifts} />
        </label>
      ) : (
        <p className="text-xs text-glitch-muted" data-testid="gifts-portrait-only">
          {t("live.form.giftsPortraitOnly")}
        </p>
      )}
      <Button type="submit" disabled={!title.trim() || create.isPending}>
        {create.isPending ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : <Radio aria-hidden />}
        {t("live.form.create")}
      </Button>
    </form>
  );
}

function Studio({ id }: { id: string }) {
  const t = useT();
  const me = useShell().data?.me;
  const q = useBroadcast(id);
  const start = useStartBroadcast();
  const end = useEndBroadcast();
  const action = useLiveAction();
  const preview = useRef<HTMLVideoElement>(null);
  const [frames, setFrames] = useState<LaneFrame[]>([]);
  const room = useRef<Room | null>(null);
  const [joinedStage, setSeated] = useState(false);
  const [joining, setJoining] = useState(false);

  useEffect(() => () => void room.current?.disconnect(), []);
  const state = q.data?.broadcast.state;
  useEffect(() => {
    if (state === "ENDED" || state === "FAILED" || state === "CANCELLED") {
      void room.current?.disconnect();
      room.current = null;
    }
  }, [state]);
  const seated = joinedStage && state !== "ENDED" && state !== "FAILED" && state !== "CANCELLED";

  const join = async (screen: boolean) => {
    setJoining(true);
    try {
      const seat = await joinStage(id, me?.displayName ?? "");
      const lk = await import("livekit-client");
      const r = room.current ?? new lk.Room({ adaptiveStream: true, dynacast: true, disconnectOnPageLeave: true });
      if (!room.current) {
        await r.connect(seat.url, seat.token);
        room.current = r;
      }
      if (screen) {
        await r.localParticipant.setScreenShareEnabled(true, { audio: true });
      } else {
        try {
          await r.localParticipant.enableCameraAndMicrophone();
        } catch {
          toast.message(t("live.preflight.permission"));
        }
      }
      const source = screen ? lk.Track.Source.ScreenShare : lk.Track.Source.Camera;
      const pub = r.localParticipant.getTrackPublication(source);
      if (pub?.track && preview.current) pub.track.attach(preview.current);
      setSeated(true);
    } catch {
      toast.error(t("live.preflight.joinFailed"));
    } finally {
      setJoining(false);
    }
  };

  if (q.isLoading) return <PageSkeleton />;
  if (q.isError || !q.data) {
    return q.error instanceof BffError && q.error.status === 404 ? (
      <EmptyState icon={Radio} title={t("live.notFound")} description={t("live.notFoundBody")} />
    ) : (
      <ErrorState onRetry={() => void q.refetch()} />
    );
  }
  const b = q.data.broadcast;
  const host = b.role === "HOST";
  return (
    <div className={cn("grid justify-center gap-4", b.orientation === "LANDSCAPE" ? "lg:grid-cols-[minmax(0,1fr)_22rem]" : "lg:grid-cols-[auto_22rem]")}>
      <div className="space-y-3">
        <div className="flex flex-wrap items-center gap-2">
          <h2 className="font-display text-xl font-semibold text-glitch-text">{b.title}</h2>
          <span
            data-testid="live-state"
            data-state={b.state}
            className={b.state === "LIVE" ? "rounded-full bg-glitch-danger px-2 py-0.5 text-xs font-semibold text-white" : "rounded-full bg-glitch-surface-2 px-2 py-0.5 text-xs text-glitch-muted"}
          >
            {t(`live.state.${b.state}`)}
          </span>
        </div>
        <div className={cn("relative overflow-hidden rounded-2xl bg-black", liveStage(b.orientation))}>
          <video ref={preview} className="size-full object-cover" muted playsInline autoPlay data-testid="live-preview" />
          {!seated ? <p className="absolute inset-0 grid place-items-center text-sm text-white/70">{t("live.preflight.title")}</p> : null}
          {/* The host sees LEGENDARY gifts too; a click opens that live in a new tab (the studio stays on air). */}
          <LegendaryBanner frames={frames} current={b.id} newTab />
        </div>
        <div className="flex flex-wrap gap-2">
          {!seated && !["ENDED", "FAILED", "CANCELLED"].includes(b.state) ? (
            <>
              <Button onClick={() => void join(false)} disabled={joining}>
                {joining ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : <Camera aria-hidden />} {t("live.preflight.join")}
              </Button>
              <Button variant="outline" onClick={() => void join(true)} disabled={joining}>
                <MonitorUp aria-hidden /> {t("live.preflight.screen")}
              </Button>
            </>
          ) : null}
          {host && b.state === "DRAFT" ? (
            <Button
              disabled={!seated || start.isPending}
              onClick={() => start.mutate(b, { onError: (err) => toast.error(t("live.startFailed"), { description: err instanceof BffError ? err.message : undefined }) })}
            >
              <Radio aria-hidden /> {t("live.start")}
            </Button>
          ) : null}
          {host && !["ENDED", "FAILED", "CANCELLED"].includes(b.state) ? (
            <Button variant="outline" className="text-glitch-danger" onClick={() => end.mutate(b.id)} disabled={end.isPending}>
              <Square aria-hidden /> {t("live.end")}
            </Button>
          ) : null}
        </div>
        {host && b.orientation === "PORTRAIT" && !["ENDED", "FAILED", "CANCELLED"].includes(b.state) ? (
          <label className="flex w-fit items-center gap-3 text-sm text-glitch-text">
            {t("live.flares.allowGifts")}
            <Switch
              checked={b.gifts_enabled}
              disabled={action.isPending}
              onCheckedChange={(on) =>
                action.mutate(
                  { id: b.id, path: "moderation", body: { action: on ? "ENABLE_GIFTS" : "DISABLE_GIFTS" } },
                  { onError: () => toast.error(t("live.flares.failed")) },
                )
              }
            />
          </label>
        ) : null}
        {/* The host's gift goal (GL-ADR-046): vertical lives take gifts. */}
        {host && b.orientation === "PORTRAIT" && !["ENDED", "FAILED", "CANCELLED"].includes(b.state) ? (
          <GoalEditor broadcastId={b.id} live={b.state === "LIVE" || b.state === "RECONNECTING"} />
        ) : null}
        {b.state === "STARTING" ? (
          <p className="flex items-center gap-2 text-sm text-glitch-muted" aria-live="polite">
            <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> {t("live.starting")}
          </p>
        ) : null}
        {b.state === "FAILED" ? <p className="text-sm text-glitch-danger">{t("live.failedBody")}</p> : null}
        {b.state === "ENDED" ? <p className="text-sm text-glitch-muted">{t("live.ended")}</p> : null}
      </div>
      {watchable(b.state) ? (
        <LiveChat
          broadcastId={b.id}
          onFrame={(f) => setFrames((fs) => [...fs.slice(-40), f])}
          hostId={b.host_user_id}
          moderate={
            host
              ? (userId, act) =>
                  action.mutate(
                    { id: b.id, path: "moderation", body: { action: act, user_id: userId } },
                    {
                      onSuccess: () => toast.success(act === "BAN_WATCH" ? t("live.chat.removed") : t("live.chat.banned")),
                      onError: () => toast.error(t("live.chat.moderateFailed")),
                    },
                  )
              : undefined
          }
        />
      ) : null}
    </div>
  );
}

/** /app/live/studio: set up, preflight, go live, end (GL-ADR-040). */
export function LiveStudio() {
  const t = useT();
  const params = useSearchParams();
  const pathname = usePathname();
  const id = params.get("id");
  return (
    <div className="mx-auto w-full max-w-6xl space-y-5 px-4 py-6" data-path={pathname}>
      <header>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("live.studio")}</h1>
        <p className="text-sm text-glitch-muted">{t("live.studioSub")}</p>
      </header>
      {id ? <Studio id={id} /> : <CreateForm />}
    </div>
  );
}
