"use client";

import Link from "next/link";
import { AtSign, Hash, Sparkles, ThumbsDown, ThumbsUp } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { sendDigestFeedback, type CatchupDigestWire, type CatchupEntryWire, type FeedbackReason } from "@/lib/catchup/api";
import { cn } from "@/lib/utils";

const REASONS: FeedbackReason[] = ["MISSED_IMPORTANT", "INACCURATE", "TOO_LONG", "NOT_USEFUL"];

/** Link to the first cited message of an entry (the workspace scrolls to #msg-<id>). */
export function messageHref(slug: string, channelId: string | undefined, messageIds: string[]): string | null {
  if (!channelId) return null;
  const first = messageIds[0];
  return `/app/communities/${encodeURIComponent(slug)}/channels/${encodeURIComponent(channelId)}${first ? `#msg-${first}` : ""}`;
}

function Source({ slug, channelId, ids, channelName }: { slug: string; channelId?: string; ids: string[]; channelName?: string }) {
  const t = useT();
  const href = messageHref(slug, channelId, ids);
  if (!href) return null;
  return (
    <Link
      href={href}
      className="inline-flex items-center gap-1 rounded-md text-xs text-glitch-accent hover:underline focus-visible:ring-2 focus-visible:ring-glitch-accent focus-visible:outline-none"
    >
      {channelName ? (
        <>
          <Hash className="size-3" aria-hidden />
          {channelName}
        </>
      ) : null}
      <span>{t("catchup.viewSource", { count: ids.length, n: ids.length })}</span>
    </Link>
  );
}

function Feedback({ digestId }: { digestId: string }) {
  const t = useT();
  const [sent, setSent] = useState<1 | -1 | null>(null);
  const [asking, setAsking] = useState(false);

  async function send(rating: 1 | -1, reason?: FeedbackReason) {
    try {
      await sendDigestFeedback(digestId, rating, reason);
      setSent(rating);
      setAsking(false);
      toast.success(t("catchup.feedbackThanks"));
    } catch {
      toast.error(t("catchup.feedbackFailed"));
    }
  }

  if (sent !== null) return <p className="text-xs text-glitch-muted">{t("catchup.feedbackThanks")}</p>;
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs text-glitch-muted">
      <span>{t("catchup.feedbackAsk")}</span>
      <Button size="sm" variant="ghost" onClick={() => void send(1)} aria-label={t("catchup.feedbackUp")}>
        <ThumbsUp className="size-4" aria-hidden />
      </Button>
      <Button size="sm" variant="ghost" onClick={() => setAsking((v) => !v)} aria-expanded={asking} aria-label={t("catchup.feedbackDown")}>
        <ThumbsDown className="size-4" aria-hidden />
      </Button>
      {asking ? (
        <div className="flex flex-wrap gap-1.5" role="group" aria-label={t("catchup.feedbackWhy")}>
          {REASONS.map((r) => (
            <Button key={r} size="sm" variant="outline" onClick={() => void send(-1, r)}>
              {t(`catchup.reason.${r}`)}
            </Button>
          ))}
        </div>
      ) : null}
    </div>
  );
}

/**
 * One digest (AI-5). Every entry links to the messages it was written from;
 * Catch-up already dropped entries the reader can no longer see.
 */
export function CatchupDigest({
  digest,
  slug,
  channelNames,
  className,
}: {
  digest: CatchupDigestWire;
  slug: string;
  channelNames: Record<string, string>;
  className?: string;
}) {
  const t = useT();
  const name = (id?: string) => (id ? channelNames[id] : undefined);

  if (digest.quiet) {
    return (
      <p className={cn("rounded-xl bg-glitch-surface p-4 text-sm text-glitch-muted ring-1 ring-glitch-border/60", className)}>
        {digest.unread_total > 0 ? t("catchup.quietFew", { count: digest.unread_total, n: digest.unread_total }) : t("catchup.quietNone")}
      </p>
    );
  }

  return (
    <div className={cn("space-y-6", className)}>
      {digest.highlights.length > 0 ? (
        <section aria-labelledby="catchup-highlights" className="space-y-3">
          <h2 id="catchup-highlights" className="flex items-center gap-2 text-sm font-semibold text-glitch-text">
            <Sparkles className="size-4 text-glitch-accent" aria-hidden />
            {t("catchup.highlights")}
          </h2>
          <ol className="space-y-2">
            {digest.highlights.map((h, i) => (
              <li key={i} className="rounded-xl bg-glitch-surface p-3 ring-1 ring-glitch-border/60">
                <p className="font-medium text-glitch-text">{h.title}</p>
                {h.why ? <p className="mt-0.5 text-sm text-glitch-muted">{h.why}</p> : null}
                <div className="mt-1.5">
                  <Source slug={slug} channelId={h.channel_id} ids={h.message_ids} channelName={name(h.channel_id)} />
                </div>
              </li>
            ))}
          </ol>
        </section>
      ) : null}

      {digest.for_you.length > 0 ? (
        <section aria-labelledby="catchup-for-you" className="space-y-3">
          <h2 id="catchup-for-you" className="flex items-center gap-2 text-sm font-semibold text-glitch-text">
            <AtSign className="size-4 text-glitch-accent" aria-hidden />
            {t("catchup.forYou")}
          </h2>
          <EntryList entries={digest.for_you} slug={slug} name={name} />
        </section>
      ) : null}

      {digest.channels.length > 0 ? (
        <section aria-labelledby="catchup-channels" className="space-y-4">
          <h2 id="catchup-channels" className="text-sm font-semibold text-glitch-text">
            {t("catchup.byChannel")}
          </h2>
          {digest.channels.map((c) => (
            <div key={c.channel_id} className="space-y-1.5">
              <h3 className="flex items-center gap-1.5 text-sm font-medium text-glitch-text">
                <Hash className="size-3.5 text-glitch-muted" aria-hidden />
                {name(c.channel_id) ?? t("catchup.aChannel")}
                {c.unread ? (
                  <span className="text-xs font-normal text-glitch-muted">· {t("catchup.unread", { count: c.unread, n: c.unread })}</span>
                ) : null}
              </h3>
              <EntryList entries={c.bullets.map((b) => ({ ...b, channel_id: c.channel_id }))} slug={slug} name={() => undefined} />
            </div>
          ))}
        </section>
      ) : null}

      <div className="flex flex-col gap-2 border-t border-glitch-border/60 pt-3 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-xs text-glitch-muted">
          {digest.generated_by === "fallback" ? t("catchup.byFallback") : t("catchup.byModel")}
        </p>
        {digest.digest_id ? <Feedback digestId={digest.digest_id} /> : null}
      </div>
    </div>
  );
}

function EntryList({ entries, slug, name }: { entries: CatchupEntryWire[]; slug: string; name: (id?: string) => string | undefined }) {
  return (
    <ul className="space-y-1.5">
      {entries.map((b, i) => (
        <li key={i} className="flex flex-col gap-0.5 rounded-lg px-1 text-sm text-glitch-text sm:flex-row sm:items-baseline sm:gap-2">
          <span className="min-w-0 flex-1">• {b.text}</span>
          <Source slug={slug} channelId={b.channel_id} ids={b.message_ids} channelName={name(b.channel_id)} />
        </li>
      ))}
    </ul>
  );
}
