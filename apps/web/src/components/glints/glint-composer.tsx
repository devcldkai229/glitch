"use client";

import { useEffect, useRef, useState } from "react";
import { BarChart3, Clapperboard, FileText, Image as ImageIcon, Images, Loader2, Music, Plus, Trash2, TriangleAlert, Upload, X } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { getUpload, useCreateGlint } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { audiencesFor, mediaFits, SIGNAL_HOURS, type Audience, type Format, type Origin, type RelayKind, type UploadState } from "@/lib/glints/types";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";
import { checkUpload, uploadGlintMedia } from "@/lib/glints/upload";
import { cn } from "@/lib/utils";

/** Where the composer posts. The server re-checks the permission and resolves the channel's community. */
export type ComposerPreset = {
  origin: Origin;
  communityId?: string;
  channelId?: string;
  /** Relay / Remix of a Glint the author can see (server re-checks allow_relay / allow_remix). */
  parent?: { id: string; kind: RelayKind; authorName: string };
};

const FORMATS: Array<{ f: Format; icon: typeof FileText }> = [
  { f: "TEXT", icon: FileText },
  { f: "PHOTO", icon: ImageIcon },
  { f: "GALLERY", icon: Images },
  { f: "VIDEO", icon: Clapperboard },
  { f: "AUDIO", icon: Music },
  { f: "POLL", icon: BarChart3 },
];

const ACCEPT: Record<Format, string> = {
  TEXT: "",
  POLL: "",
  PHOTO: "image/jpeg,image/png,image/webp,image/gif",
  GALLERY: "image/jpeg,image/png,image/webp,image/gif",
  VIDEO: "video/mp4,video/webm,video/quicktime",
  AUDIO: "audio/mpeg,audio/mp4,audio/ogg,audio/wav,audio/webm,image/jpeg,image/png,image/webp",
};

type Item = {
  key: string;
  name: string;
  kind: "IMAGE" | "VIDEO" | "AUDIO";
  preview: string | null;
  pct: number;
  assetId: string | null;
  state: UploadState | "UPLOADING" | "ERROR";
  alt: string;
};

const SELECT =
  "h-9 w-full rounded-lg border border-glitch-border bg-glitch-surface px-2.5 text-sm text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent";

export function GlintComposer({ open, onOpenChange, preset }: { open: boolean; onOpenChange: (o: boolean) => void; preset: ComposerPreset }) {
  const t = useT();
  const create = useCreateGlint();
  const [format, setFormat] = useState<Format>("TEXT");
  const [title, setTitle] = useState("");
  const [caption, setCaption] = useState("");
  const [audience, setAudience] = useState<Audience>(audiencesFor(preset.origin)[0]);
  const [discoverable, setDiscoverable] = useState(true);
  const [allowComments, setAllowComments] = useState(true);
  const [topics, setTopics] = useState("");
  const [poll, setPoll] = useState<string[]>(["", ""]);
  const [items, setItems] = useState<Item[]>([]);
  const [allowRelay, setAllowRelay] = useState(false);
  const [allowRemix, setAllowRemix] = useState(false);
  const [signal, setSignal] = useState(false);
  const [room, setRoom] = useState("");
  // Drop-In: voice rooms of the destination community the workspace already knows.
  const bundle = useCommunityWorkspaceStore((s) => (preset.communityId ? s.bundles[preset.communityId] : undefined));
  const rooms = preset.origin === "PERSONAL" ? [] : (bundle?.channels ?? []).filter((c) => c.channelType === "VOICE" && c.state === "ACTIVE");
  const fileRef = useRef<HTMLInputElement>(null);
  const abort = useRef<AbortController | null>(null);

  useEffect(() => {
    if (!open) return;
    abort.current = new AbortController();
    return () => abort.current?.abort();
  }, [open]);

  // Poll processing state of uploaded files until each settles.
  useEffect(() => {
    const pending = items.filter((i) => i.assetId && (i.state === "UPLOADED" || i.state === "PROCESSING" || i.state === "SCANNING"));
    if (!open || pending.length === 0) return;
    const timer = window.setTimeout(async () => {
      for (const it of pending) {
        try {
          const a = await getUpload(it.assetId!, abort.current?.signal);
          setItems((xs) => xs.map((x) => (x.key === it.key ? { ...x, state: a.state } : x)));
        } catch {
          /* next tick retries */
        }
      }
    }, 2000);
    return () => window.clearTimeout(timer);
  }, [items, open]);

  const reset = () => {
    setFormat("TEXT");
    setTitle("");
    setCaption("");
    setTopics("");
    setPoll(["", ""]);
    setSignal(false);
    setRoom("");
    items.forEach((i) => i.preview && URL.revokeObjectURL(i.preview));
    setItems([]);
  };

  const addFiles = (files: FileList | null) => {
    if (!files) return;
    for (const file of Array.from(files)) {
      const c = checkUpload(file);
      if (!c.ok) {
        toast.error(c.reason === "type" ? t("glints.composer.mediaType", { name: file.name }) : t("glints.composer.mediaSize", { name: file.name }));
        continue;
      }
      const key = `${file.name}-${file.size}-${Math.random().toString(36).slice(2)}`;
      const preview = c.kind === "IMAGE" ? URL.createObjectURL(file) : null;
      setItems((xs) => [...xs, { key, name: file.name, kind: c.kind, preview, pct: 0, assetId: null, state: "UPLOADING", alt: "" }]);
      void uploadGlintMedia(
        file,
        (pct) => setItems((xs) => xs.map((x) => (x.key === key ? { ...x, pct } : x))),
        abort.current?.signal,
      )
        .then((a) => setItems((xs) => xs.map((x) => (x.key === key ? { ...x, assetId: a.asset_id, state: a.state, pct: 100 } : x))))
        .catch(() => setItems((xs) => xs.map((x) => (x.key === key ? { ...x, state: "ERROR" } : x))));
    }
  };

  const kinds = items.map((i) => i.kind);
  const fits = mediaFits(format, kinds);
  const uploading = items.some((i) => i.state === "UPLOADING");
  const broken = items.some((i) => i.state === "ERROR" || i.state === "FAILED" || i.state === "REJECTED");
  const pollOk = format !== "POLL" || (poll.filter((o) => o.trim()).length >= 2 && poll.every((o) => o.trim().length <= 120));
  const textOk = format !== "TEXT" || caption.trim().length > 0;
  const valid = fits && !uploading && !broken && pollOk && textOk && caption.length <= 4000;
  const audiences = audiencesFor(preset.origin);

  const submit = (publish: boolean) => {
    create.mutate(
      {
        origin_type: preset.origin,
        community_id: preset.origin === "COMMUNITY" ? preset.communityId : undefined,
        channel_id: preset.origin === "CHANNEL" ? preset.channelId : undefined,
        format,
        title: title.trim() || undefined,
        caption,
        audience,
        discoverable: audience === "PUBLIC" && discoverable,
        allow_comments: allowComments,
        topics: topics
          .split(/[,\s]+/)
          .map((x) => x.trim())
          .filter(Boolean)
          .slice(0, 5),
        media: items.filter((i) => i.assetId).map((i) => ({ asset_id: i.assetId!, alt_text: i.alt.trim() || null })),
        poll_options: format === "POLL" ? poll.map((o) => o.trim()).filter(Boolean) : [],
        publish,
        parent_glint_id: preset.parent?.id,
        relay_kind: preset.parent?.kind,
        allow_relay: allowRelay,
        allow_remix: allowRelay && allowRemix,
        expires_at: signal ? new Date(Date.now() + SIGNAL_HOURS * 3_600_000).toISOString() : undefined,
        cta: room ? { type: "VOICE_CHANNEL", target_id: room } : undefined,
      },
      {
        onSuccess: (g) => {
          toast.success(!publish ? t("glints.composer.drafted") : g.state === "PUBLISHED" ? t("glints.composer.published") : t("glints.composer.waiting"));
          reset();
          onOpenChange(false);
        },
        onError: (err) => {
          const detail = err instanceof BffError && err.status === 400 ? err.message : undefined;
          toast.error(t("glints.composer.failed"), { description: detail });
        },
      },
    );
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-h-[92svh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>
            {preset.parent
              ? t(preset.parent.kind === "REMIX" ? "glints.relay.composerRemix" : "glints.relay.composerRelay", { name: preset.parent.authorName })
              : t("glints.composer.title")}
          </DialogTitle>
          <DialogDescription>
            {t("glints.composer.destination")}:{" "}
            {preset.origin === "PERSONAL"
              ? t("glints.composer.destPersonal")
              : preset.origin === "COMMUNITY"
                ? t("glints.composer.destCommunity")
                : t("glints.composer.destChannel")}
          </DialogDescription>
        </DialogHeader>

        <fieldset className="space-y-2">
          <legend className="text-sm font-medium text-glitch-text">{t("glints.composer.format")}</legend>
          <div className="grid grid-cols-3 gap-1.5 sm:grid-cols-6" role="radiogroup" aria-label={t("glints.composer.format")}>
            {FORMATS.map(({ f, icon: Icon }) => (
              <button
                key={f}
                type="button"
                role="radio"
                aria-checked={format === f}
                onClick={() => setFormat(f)}
                className={cn(
                  "flex flex-col items-center gap-1 rounded-lg border px-2 py-2 text-xs outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  format === f ? "border-glitch-accent bg-glitch-accent/10 text-glitch-text" : "border-glitch-border text-glitch-muted hover:text-glitch-text",
                )}
              >
                <Icon className="size-4" aria-hidden />
                {t(`glints.format.${f}`)}
              </button>
            ))}
          </div>
          {!fits && (items.length > 0 || format !== "TEXT") && format !== "POLL" ? (
            <p className="text-xs text-glitch-muted">{t("glints.composer.needs", { need: t(`glints.need.${format}`) })}</p>
          ) : null}
        </fieldset>

        <div className="space-y-1.5">
          <Label htmlFor="glint-title">{t("glints.composer.titleLabel")}</Label>
          <Input id="glint-title" value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
        </div>
        <div className="space-y-1.5">
          <div className="flex items-center justify-between">
            <Label htmlFor="glint-caption">{t("glints.composer.caption")}</Label>
            <span className="text-xs tabular-nums text-glitch-muted">{t("glints.composer.chars", { n: caption.length, max: 4000 })}</span>
          </div>
          <Textarea
            id="glint-caption"
            value={caption}
            maxLength={4000}
            rows={4}
            placeholder={t("glints.composer.captionPlaceholder")}
            onChange={(e) => setCaption(e.target.value)}
          />
        </div>

        {format !== "TEXT" && format !== "POLL" ? (
          <div className="space-y-2">
            <span className="text-sm font-medium text-glitch-text">{t("glints.composer.media")}</span>
            <ul className="space-y-2">
              {items.map((it) => (
                <li key={it.key} className="flex items-start gap-2 rounded-lg border border-glitch-border p-2">
                  {it.preview ? (
                    // eslint-disable-next-line @next/next/no-img-element -- local object URL preview
                    <img src={it.preview} alt="" className="size-14 rounded object-cover" />
                  ) : (
                    <span className="grid size-14 place-items-center rounded bg-glitch-surface-2 text-glitch-muted">
                      {it.kind === "VIDEO" ? <Clapperboard className="size-5" aria-hidden /> : <Music className="size-5" aria-hidden />}
                    </span>
                  )}
                  <div className="min-w-0 flex-1 space-y-1">
                    <p className="truncate text-sm text-glitch-text">{it.name}</p>
                    <p className="flex items-center gap-1 text-xs text-glitch-muted" aria-live="polite">
                      {it.state === "UPLOADING" ? (
                        <>
                          <Loader2 className="size-3 motion-safe:animate-spin" aria-hidden /> {t("glints.composer.uploading", { pct: it.pct })}
                        </>
                      ) : it.state === "READY" ? (
                        t("glints.composer.ready")
                      ) : it.state === "ERROR" || it.state === "FAILED" || it.state === "REJECTED" ? (
                        <>
                          <TriangleAlert className="size-3 text-glitch-danger" aria-hidden /> {t("glints.composer.mediaFailed")}
                        </>
                      ) : (
                        <>
                          <Loader2 className="size-3 motion-safe:animate-spin" aria-hidden /> {t("glints.composer.processing")}
                        </>
                      )}
                    </p>
                    {it.kind === "IMAGE" ? (
                      <Input
                        value={it.alt}
                        maxLength={1000}
                        aria-label={t("glints.composer.altText")}
                        placeholder={t("glints.composer.altText")}
                        onChange={(e) => setItems((xs) => xs.map((x) => (x.key === it.key ? { ...x, alt: e.target.value } : x)))}
                        className="h-8 text-xs"
                      />
                    ) : null}
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("glints.composer.removeMedia", { name: it.name })}
                    onClick={() => setItems((xs) => xs.filter((x) => x.key !== it.key))}
                  >
                    <X aria-hidden />
                  </Button>
                </li>
              ))}
            </ul>
            <input
              ref={fileRef}
              type="file"
              className="sr-only"
              tabIndex={-1}
              multiple={format === "GALLERY" || format === "AUDIO"}
              accept={ACCEPT[format]}
              onChange={(e) => {
                addFiles(e.target.files);
                e.target.value = "";
              }}
            />
            <Button type="button" variant="outline" size="sm" onClick={() => fileRef.current?.click()}>
              <Upload aria-hidden /> {t("glints.composer.addMedia")}
            </Button>
          </div>
        ) : null}

        {format === "POLL" ? (
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium text-glitch-text">{t("glints.composer.poll")}</legend>
            {poll.map((o, i) => (
              <div key={i} className="flex items-center gap-2">
                <Input
                  value={o}
                  maxLength={120}
                  aria-label={t("glints.composer.pollOption", { n: i + 1 })}
                  placeholder={t("glints.composer.pollOption", { n: i + 1 })}
                  onChange={(e) => setPoll((ps) => ps.map((p, j) => (j === i ? e.target.value : p)))}
                />
                {poll.length > 2 ? (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("glints.composer.removeOption", { n: i + 1 })}
                    onClick={() => setPoll((ps) => ps.filter((_, j) => j !== i))}
                  >
                    <Trash2 aria-hidden />
                  </Button>
                ) : null}
              </div>
            ))}
            {poll.length < 4 ? (
              <Button type="button" variant="outline" size="sm" onClick={() => setPoll((ps) => [...ps, ""])}>
                <Plus aria-hidden /> {t("glints.composer.addOption")}
              </Button>
            ) : null}
          </fieldset>
        ) : null}

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1.5">
            <Label htmlFor="glint-audience">{t("glints.composer.audience")}</Label>
            <select id="glint-audience" className={SELECT} value={audience} onChange={(e) => setAudience(e.target.value as Audience)}>
              {audiences.map((a) => (
                <option key={a} value={a}>
                  {t(`glints.audience.${a}`)}
                </option>
              ))}
            </select>
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="glint-topics">{t("glints.composer.topics")}</Label>
            <Input id="glint-topics" value={topics} placeholder={t("glints.composer.topicsPlaceholder")} onChange={(e) => setTopics(e.target.value)} />
          </div>
        </div>
        <div className="space-y-2">
          {audience === "PUBLIC" ? (
            <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
              <span>
                {t("glints.composer.discoverable")}
                <span className="block text-xs text-glitch-muted">{t("glints.composer.discoverableHint")}</span>
              </span>
              <Switch checked={discoverable} onCheckedChange={setDiscoverable} />
            </label>
          ) : null}
          <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
            {t("glints.composer.allowComments")}
            <Switch checked={allowComments} onCheckedChange={setAllowComments} />
          </label>
          <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
            <span>
              {t("glints.relay.allowRelay")}
              <span className="block text-xs text-glitch-muted">{t("glints.relay.allowRelayHint")}</span>
            </span>
            <Switch checked={allowRelay} onCheckedChange={setAllowRelay} />
          </label>
          {allowRelay ? (
            <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
              <span>
                {t("glints.relay.allowRemix")}
                <span className="block text-xs text-glitch-muted">{t("glints.relay.allowRemixHint")}</span>
              </span>
              <Switch checked={allowRemix} onCheckedChange={setAllowRemix} />
            </label>
          ) : null}
          <label className="flex items-center justify-between gap-3 text-sm text-glitch-text">
            {t("glints.signal.toggle")}
            <Switch checked={signal} onCheckedChange={setSignal} />
          </label>
        </div>
        {rooms.length ? (
          <div className="space-y-1.5">
            <Label htmlFor="glint-room">{t("glints.cta.pick")}</Label>
            <select id="glint-room" className={SELECT} value={room} onChange={(e) => setRoom(e.target.value)}>
              <option value="">{t("glints.cta.none")}</option>
              {rooms.map((r) => (
                <option key={r.id} value={r.id}>
                  #{r.name}
                </option>
              ))}
            </select>
            <p className="text-xs text-glitch-muted">{t("glints.cta.hint")}</p>
          </div>
        ) : null}

        <DialogFooter>
          <Button type="button" variant="outline" disabled={!valid || create.isPending} onClick={() => submit(false)}>
            {t("glints.composer.saveDraft")}
          </Button>
          <Button type="button" disabled={!valid || create.isPending} onClick={() => submit(true)}>
            {create.isPending ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : null}
            {t("glints.composer.publish")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

export function ComposerButton({
  preset,
  label,
  size = "sm",
  variant,
  iconOnly = false,
}: {
  preset: ComposerPreset;
  label?: string;
  size?: "sm" | "default";
  variant?: "default" | "outline" | "ghost";
  /** A small round "+" (the label becomes its accessible name and tooltip). */
  iconOnly?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      {iconOnly ? (
        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label={label ?? t("glints.create")}
          title={label ?? t("glints.create")}
          className="grid size-8 place-items-center rounded-full text-glitch-muted outline-none ring-1 ring-glitch-border/70 transition hover:bg-glitch-surface-2 hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent"
          data-testid="composer-plus"
        >
          <Plus className="size-4" aria-hidden />
        </button>
      ) : (
        <Button size={size} variant={variant} onClick={() => setOpen(true)}>
          <Plus aria-hidden /> {label ?? t("glints.create")}
        </Button>
      )}
      {open ? <GlintComposer open={open} onOpenChange={setOpen} preset={preset} /> : null}
    </>
  );
}
