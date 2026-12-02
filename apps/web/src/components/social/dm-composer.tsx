"use client";

import { FileText, Loader2, Paperclip, SendHorizontal, Smile, Sticker, X } from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
import { toast } from "sonner";

import { StickerPicker } from "@/components/community/workspace/sticker-picker";
import { Button } from "@/components/ui/button";
import { useT } from "@/i18n/provider";
import { REACTION_EMOJI_PICKER } from "@/lib/community/messaging-connection";
import { messagingErrorText } from "@/lib/messaging/errors";
import { ATTACHMENT_TYPES, attachmentTypeAllowed, MAX_FILES_PER_MESSAGE, uploadAttachment } from "@/lib/messaging/upload";
import { socialApi } from "@/lib/social/client";
import { toMessageSticker } from "@/lib/stickers/stickers";
import { cn } from "@/lib/utils";

/** Seconds between two typing announcements while the user keeps typing. */
const TYPING_EVERY_MS = 3_000;

type Draft = { key: string; file: File; pct: number; assetId?: string; error?: boolean; preview?: string };

export type ComposerSend = {
  body: string;
  sticker?: ReturnType<typeof toMessageSticker>;
  attachmentIds?: string[];
  /** Names shown on the pending row while the message is sent. */
  fileNames?: string[];
};

/**
 * DM composer (also used in a DM thread): text with Enter to send, emoji,
 * stickers, file attachments (uploaded while you type, straight to storage)
 * and typing announcements to the other participant.
 */
export function DMComposer({
  channelId,
  placeholder,
  denied,
  disabled,
  stickers = true,
  compact = false,
  onSend,
}: {
  channelId: string;
  placeholder: string;
  denied: string | null;
  disabled?: boolean;
  stickers?: boolean;
  compact?: boolean;
  onSend: (s: ComposerSend) => void;
}) {
  const t = useT();
  const [draft, setDraft] = useState("");
  const [emojiOpen, setEmojiOpen] = useState(false);
  const [stickerOpen, setStickerOpen] = useState(false);
  const [files, setFiles] = useState<Draft[]>([]);
  const [dragging, setDragging] = useState(false);
  const ref = useRef<HTMLTextAreaElement>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const typedAt = useRef(0);
  const blocked = Boolean(denied) || Boolean(disabled);
  const uploading = files.some((f) => !f.assetId && !f.error);
  const ready = files.filter((f) => f.assetId);

  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 200)}px`;
  }, [draft]);

  function announceTyping() {
    const now = Date.now();
    if (now - typedAt.current < TYPING_EVERY_MS) return;
    typedAt.current = now;
    void socialApi.typing(channelId).catch(() => {}); // best effort
  }

  function addFiles(list: FileList | File[]) {
    const incoming = [...list];
    if (incoming.length === 0) return;
    if (files.length + incoming.length > MAX_FILES_PER_MESSAGE) {
      toast.error(t("social.tooManyFiles", { n: MAX_FILES_PER_MESSAGE }));
      return;
    }
    for (const file of incoming) {
      if (!attachmentTypeAllowed(file.type)) {
        toast.error(t("social.fileType", { name: file.name }));
        continue;
      }
      const key = `${file.name}-${file.size}-${Math.random().toString(36).slice(2)}`;
      const preview = file.type.startsWith("image/") ? URL.createObjectURL(file) : undefined;
      setFiles((fs) => [...fs, { key, file, pct: 0, preview }]);
      uploadAttachment(channelId, file, (pct) => setFiles((fs) => fs.map((f) => (f.key === key ? { ...f, pct } : f))))
        .then((assetId) => setFiles((fs) => fs.map((f) => (f.key === key ? { ...f, assetId, pct: 100 } : f))))
        .catch((err) => {
          setFiles((fs) => fs.map((f) => (f.key === key ? { ...f, error: true } : f)));
          toast.error(`${t("social.uploadFailed", { name: file.name })} ${messagingErrorText(err)}`);
        });
    }
  }

  function removeFile(key: string) {
    setFiles((fs) => {
      const f = fs.find((x) => x.key === key);
      if (f?.preview) URL.revokeObjectURL(f.preview);
      return fs.filter((x) => x.key !== key);
    });
  }

  function submit() {
    const body = draft.trim();
    if (blocked || uploading || (!body && ready.length === 0)) return;
    onSend({ body, attachmentIds: ready.map((f) => f.assetId!), fileNames: ready.map((f) => f.file.name) });
    for (const f of files) if (f.preview) URL.revokeObjectURL(f.preview);
    setDraft("");
    setFiles([]);
    typedAt.current = 0;
    ref.current?.focus();
  }

  if (denied) {
    return (
      <footer className="shrink-0 px-4 pt-1 pb-4 sm:px-5">
        <p className="rounded-xl border border-glitch-border/70 bg-glitch-surface/50 px-4 py-3 text-center text-sm text-glitch-muted" role="status">
          {denied}
        </p>
      </footer>
    );
  }

  return (
    <footer
      className={cn("relative shrink-0", compact ? "px-3 pt-1 pb-3" : "px-4 pt-1 pb-4 sm:px-5")}
      onDragOver={(e) => {
        if (e.dataTransfer.types.includes("Files")) {
          e.preventDefault();
          setDragging(true);
        }
      }}
      onDragLeave={() => setDragging(false)}
      onDrop={(e) => {
        if (e.dataTransfer.files.length === 0) return;
        e.preventDefault();
        setDragging(false);
        addFiles(e.dataTransfer.files);
      }}
    >
      <div
        className={cn(
          "rounded-xl border bg-glitch-surface/60 focus-within:border-glitch-accent/50",
          dragging ? "border-dashed border-glitch-accent" : "border-glitch-border/70",
        )}
      >
        {files.length > 0 ? (
          <ul className="flex gap-2 overflow-x-auto border-b border-glitch-border/50 p-2" aria-label={t("social.attach")}>
            {files.map((f) => (
              <li key={f.key} className="relative size-20 shrink-0 overflow-hidden rounded-lg bg-glitch-surface-2 ring-1 ring-glitch-border">
                {f.preview ? (
                  // eslint-disable-next-line @next/next/no-img-element -- local object URL preview
                  <img src={f.preview} alt={f.file.name} className="size-full object-cover" />
                ) : (
                  <div className="flex size-full flex-col items-center justify-center gap-1 p-1 text-center">
                    <FileText className="size-5 text-glitch-muted" aria-hidden />
                    <span className="line-clamp-2 text-[10px] break-all text-glitch-muted">{f.file.name}</span>
                  </div>
                )}
                {!f.assetId && !f.error ? (
                  <div className="absolute inset-0 grid place-items-center bg-black/45 text-[11px] font-semibold text-white" role="status">
                    {f.pct}%
                  </div>
                ) : null}
                {f.error ? <div className="absolute inset-0 bg-glitch-danger/40" aria-label={t("social.uploadFailed", { name: f.file.name })} /> : null}
                <button
                  type="button"
                  onClick={() => removeFile(f.key)}
                  className="absolute top-1 right-1 grid size-5 place-items-center rounded-full bg-black/70 text-white hover:bg-black"
                  aria-label={t("social.removeFile", { name: f.file.name })}
                >
                  <X className="size-3" aria-hidden />
                </button>
              </li>
            ))}
          </ul>
        ) : null}
        <div className="flex items-end gap-1 px-2 py-1.5">
          <input
            ref={fileInput}
            type="file"
            multiple
            hidden
            accept={ATTACHMENT_TYPES.join(",")}
            onChange={(e) => {
              if (e.target.files) addFiles(e.target.files);
              e.target.value = "";
            }}
          />
          <Button
            type="button"
            variant="ghost"
            size="sm"
            className="size-9 shrink-0 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
            aria-label={t("social.attach")}
            title={t("social.attach")}
            disabled={blocked}
            onClick={() => fileInput.current?.click()}
          >
            <Paperclip className="size-[18px]" />
          </Button>
          <label className="min-w-0 flex-1">
            <span className="sr-only">{placeholder}</span>
            <textarea
              ref={ref}
              rows={1}
              value={draft}
              maxLength={4000}
              disabled={blocked}
              onChange={(e) => {
                setDraft(e.target.value);
                if (e.target.value.trim()) announceTyping();
              }}
              onPaste={(e) => {
                if (e.clipboardData.files.length > 0) {
                  e.preventDefault();
                  addFiles(e.clipboardData.files);
                }
              }}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  submit();
                }
              }}
              placeholder={placeholder}
              className="block max-h-[200px] min-h-9 w-full resize-none bg-transparent px-1 py-2 text-[15px] leading-5 text-glitch-text outline-none placeholder:text-glitch-muted"
            />
          </label>
          <div className="relative">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="size-9 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
              aria-label={t("composer.emoji")}
              aria-expanded={emojiOpen}
              onClick={() => {
                setStickerOpen(false);
                setEmojiOpen((o) => !o);
              }}
            >
              <Smile className="size-[18px]" />
            </Button>
            {emojiOpen ? (
              <div className="absolute right-0 bottom-full z-20 mb-2 grid w-max grid-cols-6 gap-0.5 rounded-xl border border-glitch-border/70 bg-glitch-surface p-2 shadow-2xl">
                {REACTION_EMOJI_PICKER.map((em) => (
                  <button
                    key={em}
                    type="button"
                    className="rounded-md p-1.5 text-lg hover:bg-glitch-surface-2"
                    onClick={() => {
                      setDraft((d) => d + em);
                      setEmojiOpen(false);
                      ref.current?.focus();
                    }}
                  >
                    {em}
                  </button>
                ))}
              </div>
            ) : null}
          </div>
          {stickers ? (
            <div className="relative">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                className="size-9 rounded-lg p-0 text-glitch-muted hover:text-glitch-text"
                aria-label={t("stickers.open")}
                aria-expanded={stickerOpen}
                onClick={() => {
                  setEmojiOpen(false);
                  setStickerOpen((o) => !o);
                }}
              >
                <Sticker className="size-[18px]" />
              </Button>
              {stickerOpen ? (
                <StickerPicker
                  onClose={() => {
                    setStickerOpen(false);
                    ref.current?.focus();
                  }}
                  onPick={(s, pack) => {
                    onSend({ body: "", sticker: toMessageSticker(s, pack?.name) });
                    setStickerOpen(false);
                  }}
                />
              ) : null}
            </div>
          ) : null}
          <Button
            type="button"
            size="sm"
            disabled={blocked || uploading || (!draft.trim() && ready.length === 0)}
            onClick={submit}
            className="size-9 rounded-lg bg-glitch-accent p-0 text-glitch-bg hover:bg-glitch-accent/90 disabled:bg-glitch-surface-2 disabled:text-glitch-muted"
            aria-label={t("social.send")}
            title={uploading ? t("composer.waitUploads") : t("social.sendHint")}
          >
            {uploading ? <Loader2 className="size-4 motion-safe:animate-spin" aria-hidden /> : <SendHorizontal className="size-4" aria-hidden />}
          </Button>
        </div>
      </div>
      {dragging ? <p className="mt-1 text-center text-[11px] text-glitch-accent">{t("social.dropFiles")}</p> : null}
    </footer>
  );
}
