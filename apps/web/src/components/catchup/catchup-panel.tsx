"use client";

import { useQueryClient } from "@tanstack/react-query";
import { CheckCheck, Loader2, RefreshCw, Sparkles } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { toast } from "sonner";

import { CatchupDigest } from "@/components/catchup/catchup-digest";
import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import {
  catchupEventsUrl,
  type CatchupChannelEvent,
  type CatchupDigestWire,
  type CatchupScopeEvent,
} from "@/lib/catchup/api";
import { messagingApi } from "@/lib/messaging/live-client";

type Stream =
  | { state: "loading"; scope: CatchupScopeEvent | null; found: CatchupChannelEvent[] }
  | { state: "done"; digest: CatchupDigestWire }
  | { state: "error"; code: string };

/**
 * Streams one community's catch-up (AI-5) over SSE: unread scope first, then
 * points per channel as segments are summarised, then the digest. The
 * EventSource is closed on the final event so it never reconnects (a
 * reconnect would start a new catch-up).
 */
function useCatchupStream(communityId: string) {
  const [stream, setStream] = useState<Stream>({ state: "loading", scope: null, found: [] });
  const [run, setRun] = useState(0);
  const source = useRef<EventSource | null>(null);

  useEffect(() => {
    const es = new EventSource(catchupEventsUrl(communityId));
    source.current = es;
    let finished = false;
    const finish = (next: Stream) => {
      finished = true;
      es.close();
      setStream(next);
    };
    const parse = <T,>(ev: MessageEvent): T | null => {
      try {
        return JSON.parse(String(ev.data)) as T;
      } catch {
        return null;
      }
    };
    es.addEventListener("scope", (ev) => {
      const scope = parse<CatchupScopeEvent>(ev as MessageEvent);
      if (scope) setStream((s) => (s.state === "loading" ? { ...s, scope } : s));
    });
    es.addEventListener("channel", (ev) => {
      const ch = parse<CatchupChannelEvent>(ev as MessageEvent);
      if (ch) setStream((s) => (s.state === "loading" ? { ...s, found: [...s.found.filter((f) => f.channel_id !== ch.channel_id), ch] } : s));
    });
    es.addEventListener("digest", (ev) => {
      const digest = parse<CatchupDigestWire>(ev as MessageEvent);
      finish(digest ? { state: "done", digest } : { state: "error", code: "unavailable" });
    });
    es.addEventListener("error", (ev) => {
      // A server `error` event carries a code; a transport error has no data.
      const body = "data" in ev ? parse<{ error?: string }>(ev as MessageEvent) : null;
      if (!finished) finish({ state: "error", code: body?.error ?? "unavailable" });
    });
    return () => {
      finished = true;
      es.close();
    };
  }, [communityId, run]);

  const retry = useCallback(() => {
    setStream({ state: "loading", scope: null, found: [] });
    setRun((n) => n + 1);
  }, []);
  return { stream, retry };
}

export function CatchupPanel({
  communityId,
  slug,
  channelNames,
}: {
  communityId: string;
  slug: string;
  channelNames: Record<string, string>;
}) {
  const t = useT();
  const queryClient = useQueryClient();
  const { stream, retry } = useCatchupStream(communityId);
  const [marking, setMarking] = useState(false);
  const [marked, setMarked] = useState(false);

  async function markAllRead(digest: CatchupDigestWire) {
    // Only up to what the digest covered: newer messages stay unread.
    const targets = digest.covered.filter((c) => typeof c.to_seq === "number" && c.to_seq > 0);
    setMarking(true);
    const results = await Promise.allSettled(targets.map((c) => messagingApi.markRead(c.channel_id, c.to_seq as number)));
    setMarking(false);
    void queryClient.invalidateQueries({ queryKey: ["messaging", "read-states"] });
    if (results.some((r) => r.status === "rejected")) {
      toast.error(t("catchup.markFailed"));
    } else {
      setMarked(true);
      toast.success(t("catchup.marked"));
    }
  }

  if (stream.state === "error") {
    if (stream.code === "ai_disabled") {
      return <p className="rounded-xl bg-glitch-surface p-4 text-sm text-glitch-muted ring-1 ring-glitch-border/60">{t("catchup.aiDisabled")}</p>;
    }
    return (
      <ErrorState
        title={stream.code === "not_found" ? t("catchup.notFound") : t("catchup.failed")}
        description={t("states.errorBody")}
        onRetry={stream.code === "not_found" ? undefined : retry}
      />
    );
  }

  if (stream.state === "loading") {
    const scope = stream.scope;
    return (
      <div className="space-y-4" aria-live="polite" aria-busy="true">
        <p className="flex items-center gap-2 text-sm text-glitch-muted">
          <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden />
          {scope
            ? t("catchup.reading", { count: scope.unread_total, n: scope.unread_total, channels: scope.channels.length })
            : t("catchup.starting")}
        </p>
        {stream.found.length > 0 ? (
          <ul className="space-y-3">
            {stream.found.map((c) => (
              <li key={c.channel_id} className="rounded-xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60">
                <p className="text-xs font-medium text-glitch-muted"># {channelNames[c.channel_id] ?? t("catchup.aChannel")}</p>
                <ul className="mt-1 space-y-1 text-sm text-glitch-text">
                  {c.bullets.map((b, i) => (
                    <li key={i}>• {b.text}</li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        ) : (
          <div className="space-y-2">
            <div className="h-16 animate-pulse rounded-xl bg-glitch-surface motion-reduce:animate-none" />
            <div className="h-16 animate-pulse rounded-xl bg-glitch-surface motion-reduce:animate-none" />
          </div>
        )}
      </div>
    );
  }

  const digest = stream.digest;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="flex items-center gap-2 text-sm text-glitch-muted">
          <Sparkles className="size-4 text-glitch-accent" aria-hidden />
          {t("catchup.covered", { count: digest.unread_total, n: digest.unread_total })}
        </p>
        <div className="flex gap-2">
          <Button size="sm" variant="ghost" onClick={retry}>
            <RefreshCw className="size-4" aria-hidden />
            {t("catchup.refresh")}
          </Button>
          {digest.covered.length > 0 ? (
            <Button size="sm" variant="outline" disabled={marking || marked} onClick={() => void markAllRead(digest)}>
              {marking ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : <CheckCheck className="size-4" aria-hidden />}
              {marked ? t("catchup.marked") : t("catchup.markAllRead")}
            </Button>
          ) : null}
        </div>
      </div>
      <CatchupDigest digest={digest} slug={slug} channelNames={channelNames} />
    </div>
  );
}
