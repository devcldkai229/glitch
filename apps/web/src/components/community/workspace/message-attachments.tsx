"use client";

import Image from "next/image";
import { useQuery } from "@tanstack/react-query";
import { Copy, Download, FileText, Link2, ShieldAlert } from "lucide-react";
import { useState } from "react";

import { useT } from "@/i18n/provider";
import { messagingApi } from "@/lib/messaging/live-client";

import { Button } from "@/components/ui/button";
import type { SampleAttachment } from "@/data/community/types";
import { cn } from "@/lib/utils";
import { useMessagingCan } from "@/hooks/messaging/use-messaging-can";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function MessageAttachments({
  attachments,
  large,
}: {
  attachments: SampleAttachment[];
  large?: boolean;
}) {
  const can = useMessagingCan();
  const canSeeQuarantine = can("MANAGE_MESSAGES");

  if (attachments.length === 0) return null;

  const visible = attachments.filter((a) => {
    if (!a.scanState || a.scanState === "CLEAN") return true;
    if (a.scanState === "PENDING" || a.scanState === "FAILED") {
      return canSeeQuarantine;
    }
    if (a.scanState === "QUARANTINED") return canSeeQuarantine;
    return false;
  });

  if (visible.length === 0) return null;

  const images = visible.filter((a) => a.kind === "image");
  const others = visible.filter((a) => a.kind !== "image");

  return (
    <div className="mt-3 space-y-3">
      {images.length > 0 ? (
        <div
          className={cn(
            "grid gap-2",
            images.length === 1 && "max-w-xl grid-cols-1",
            images.length === 2 && "max-w-2xl grid-cols-2",
            images.length >= 3 && "max-w-2xl grid-cols-3",
          )}
        >
          {images.map((att) =>
            att.kind === "image" ? (
              <ImageThumb
                key={att.id ?? att.src}
                src={att.src}
                alt={att.alt}
                large={large && images.length === 1}
                scanState={att.scanState}
              />
            ) : null,
          )}
        </div>
      ) : null}
      {others.map((att) => {
        if (att.kind === "link_preview") {
          return <LinkPreview key={att.id ?? att.url} att={att} />;
        }
        if (att.kind === "code") {
          return <CodeBlock key={att.id ?? att.language} att={att} />;
        }
        if (att.kind === "file" && att.assetId) {
          return att.mime?.startsWith("image/") && att.scanState === "CLEAN" ? (
            <LiveImage key={att.id} att={att} large={large} />
          ) : (
            <LiveFileChip key={att.id} att={att} />
          );
        }
        if (att.kind === "file") {
          return <FileChip key={att.id ?? att.filename} att={att} />;
        }
        return null;
      })}
    </div>
  );
}

function ScanBadge({
  scanState,
}: {
  scanState?: SampleAttachment["scanState"];
}) {
  const t = useT();
  if (!scanState || scanState === "CLEAN") return null;
  return (
    <span className="absolute top-2 left-2 z-10 inline-flex items-center gap-1 rounded bg-amber-500/90 px-1.5 py-0.5 text-[10px] font-semibold text-black">
      <ShieldAlert className="size-3" aria-hidden />
      {t(scanState === "QUARANTINED" ? "attachments.blocked" : "attachments.pending")}
    </span>
  );
}

function ImageThumb({
  src,
  alt,
  large,
  scanState,
}: {
  src: string;
  alt: string;
  large?: boolean;
  scanState?: SampleAttachment["scanState"];
}) {
  const t = useT();
  const setLightbox = useCommunityWorkspaceStore((s) => s.setLightboxSrc);
  const quarantined = scanState === "QUARANTINED";
  if (!src) {
    // No signed URL (object not uploaded, or still scanning): a plain tile, never <Image src="">.
    return (
      <div
        className={cn(
          "relative rounded-xl bg-glitch-surface/60 ring-1 ring-glitch-border/80",
          large ? "aspect-[16/10] w-full" : "aspect-[4/3] w-full",
        )}
        role="img"
        aria-label={alt}
      >
        <ScanBadge scanState={scanState} />
      </div>
    );
  }
  return (
    <button
      type="button"
      className={cn(
        "relative overflow-hidden rounded-xl ring-1 ring-glitch-border/80 transition hover:ring-glitch-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
        large ? "aspect-[16/10] w-full" : "aspect-[4/3] w-full",
        quarantined && "opacity-70 grayscale",
      )}
      onClick={() => !quarantined && setLightbox(src)}
      disabled={quarantined}
      title={quarantined ? t("attachments.blocked") : undefined}
    >
      <ScanBadge scanState={scanState} />
      <Image
        src={src}
        alt={alt}
        fill
        className="object-cover"
        sizes="(max-width:768px) 100vw, 480px"
      />
    </button>
  );
}

function LinkPreview({
  att,
}: {
  att: Extract<SampleAttachment, { kind: "link_preview" }>;
}) {
  return (
    <a
      href={att.url}
      target="_blank"
      rel="noreferrer"
      className="flex max-w-lg overflow-hidden rounded-xl border border-glitch-border/70 bg-glitch-surface/40 transition hover:border-glitch-accent/40"
    >
      {att.imageSrc ? (
        <span className="relative hidden w-28 shrink-0 sm:block">
          <Image
            src={att.imageSrc}
            alt=""
            fill
            className="object-cover"
            sizes="112px"
          />
        </span>
      ) : (
        <span className="flex w-12 shrink-0 items-center justify-center bg-glitch-accent/10 text-glitch-accent">
          <Link2 className="size-4" aria-hidden />
        </span>
      )}
      <span className="min-w-0 flex-1 p-3">
        <span className="block truncate text-[11px] uppercase tracking-wide text-glitch-muted">
          {att.domain}
        </span>
        <span className="mt-0.5 block truncate text-sm font-medium text-glitch-text">
          {att.title}
        </span>
        <span className="mt-1 line-clamp-2 text-xs text-glitch-muted">
          {att.description}
        </span>
      </span>
    </a>
  );
}

function CodeBlock({
  att,
}: {
  att: Extract<SampleAttachment, { kind: "code" }>;
}) {
  const t = useT();
  const [copied, setCopied] = useState(false);
  return (
    <div className="max-w-xl overflow-hidden rounded-xl border border-glitch-border/70 bg-glitch-bg">
      <div className="flex items-center justify-between border-b border-glitch-border/50 px-3 py-1.5">
        <span className="font-mono text-[11px] text-glitch-muted">
          {att.language}
        </span>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 gap-1 px-2 text-xs text-glitch-muted"
          onClick={() => {
            void navigator.clipboard?.writeText(att.code);
            setCopied(true);
            window.setTimeout(() => setCopied(false), 1500);
          }}
        >
          <Copy className="size-3" aria-hidden />
          {copied ? t("workspace.copied2") : t("workspace.copy")}
        </Button>
      </div>
      <pre className="max-h-64 overflow-auto px-3 py-3 font-mono text-[12px] leading-relaxed text-glitch-text/90">
        <code>{att.code}</code>
      </pre>
    </div>
  );
}

function FileChip({
  att,
}: {
  att: Extract<SampleAttachment, { kind: "file" }>;
}) {
  return (
    <div className="relative inline-flex max-w-sm items-center gap-2 rounded-xl border border-glitch-border/70 bg-glitch-surface/40 px-3 py-2">
      <ScanBadge scanState={att.scanState} />
      <FileText className="size-4 text-glitch-accent" aria-hidden />
      <div className="min-w-0">
        <p className="truncate text-sm text-glitch-text">{att.filename}</p>
        <p className="text-[11px] text-glitch-muted">{att.sizeLabel}</p>
      </div>
    </div>
  );
}

/** A short-lived signed URL for a live asset (#25), refreshed before it expires. */
function useAssetUrl(assetId: string, enabled = true) {
  return useQuery({
    queryKey: ["messaging", "attachment-url", assetId],
    queryFn: () => messagingApi.attachmentUrl(assetId),
    enabled,
    staleTime: 4 * 60 * 1000, // presigned for 5 minutes
    gcTime: 4 * 60 * 1000,
  });
}

function LiveImage({ att, large }: { att: Extract<SampleAttachment, { kind: "file" }>; large?: boolean }) {
  const t = useT();
  const setLightbox = useCommunityWorkspaceStore((s) => s.setLightboxSrc);
  const url = useAssetUrl(att.assetId!);
  const ratio = att.width && att.height ? `${att.width} / ${att.height}` : "4 / 3";
  return (
    <button
      type="button"
      className={cn(
        "relative block overflow-hidden rounded-xl bg-glitch-surface/50 ring-1 ring-glitch-border/80 transition hover:ring-glitch-accent/60 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
        large ? "max-w-xl" : "max-w-sm",
      )}
      style={{ aspectRatio: ratio, width: "100%" }}
      onClick={() => url.data && setLightbox(url.data.url)}
      aria-label={t("attachments.open", { name: att.filename })}
    >
      {url.data ? (
        // eslint-disable-next-line @next/next/no-img-element -- presigned, short-lived URL
        <img src={url.data.url} alt={att.filename} className="size-full object-cover" loading="lazy" decoding="async" />
      ) : url.isError ? (
        <span className="flex size-full items-center justify-center text-xs text-glitch-muted">{t("attachments.unavailable")}</span>
      ) : (
        <span className="block size-full animate-pulse bg-glitch-surface" aria-hidden />
      )}
    </button>
  );
}

function LiveFileChip({ att }: { att: Extract<SampleAttachment, { kind: "file" }> }) {
  const t = useT();
  const [busy, setBusy] = useState(false);
  const blocked = att.scanState === "QUARANTINED" || att.scanState === "FAILED";
  const pending = att.scanState === "PENDING";
  async function open() {
    if (blocked || pending || busy) return;
    setBusy(true);
    try {
      const { url } = await messagingApi.attachmentUrl(att.assetId!);
      window.open(url, "_blank", "noopener,noreferrer");
    } catch {
      /* the chip shows the state; nothing else to do */
    } finally {
      setBusy(false);
    }
  }
  return (
    <button
      type="button"
      onClick={() => void open()}
      disabled={blocked || pending}
      className="inline-flex max-w-sm items-center gap-2 rounded-xl border border-glitch-border/70 bg-glitch-surface/40 px-3 py-2 text-left transition-colors hover:bg-glitch-surface disabled:cursor-default disabled:opacity-70"
      aria-label={t("attachments.open", { name: att.filename })}
    >
      {blocked ? <ShieldAlert className="size-4 text-amber-400" aria-hidden /> : <FileText className="size-4 text-glitch-accent" aria-hidden />}
      <span className="min-w-0">
        <span className="block truncate text-sm text-glitch-text">{att.filename}</span>
        <span className="block text-[11px] text-glitch-muted">
          {blocked ? t("attachments.blocked") : pending ? t("attachments.pending") : att.sizeLabel}
        </span>
      </span>
      {!blocked && !pending ? <Download className="ml-1 size-4 text-glitch-muted" aria-hidden /> : null}
    </button>
  );
}
