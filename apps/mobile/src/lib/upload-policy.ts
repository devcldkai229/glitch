/**
 * Attachment rules the client checks before asking for an upload intent
 * (the server checks them again: domain/asset policy and plan limits).
 * Pure, so node --test runs it.
 */

/** Content types Messaging accepts. */
export const ATTACHMENT_TYPES = [
  "image/png",
  "image/jpeg",
  "image/gif",
  "image/webp",
  "video/mp4",
  "application/pdf",
  "text/plain",
  "application/zip",
] as const;
export const MAX_FILES_PER_MESSAGE = 10;

const BY_EXT: Record<string, string> = {
  png: "image/png",
  jpg: "image/jpeg",
  jpeg: "image/jpeg",
  gif: "image/gif",
  webp: "image/webp",
  mp4: "video/mp4",
  pdf: "application/pdf",
  txt: "text/plain",
  zip: "application/zip",
};

/** The picker's mime type, or one guessed from the file name; null when not allowed. */
export function attachmentType(name: string, mime?: string | null): string | null {
  const m = (mime ?? "").toLowerCase();
  if ((ATTACHMENT_TYPES as readonly string[]).includes(m)) return m;
  const ext = name.toLowerCase().split(".").pop() ?? "";
  return BY_EXT[ext] ?? null;
}

/** A file name the server accepts: no path, at most 200 characters, never empty. */
export function safeFileName(name: string | null | undefined, type: string): string {
  const base = (name ?? "").split(/[\\/]/).pop()?.trim() ?? "";
  if (base) return base.slice(-200);
  const ext = Object.entries(BY_EXT).find(([, v]) => v === type)?.[0] ?? "bin";
  return `file.${ext}`;
}

/** "1.2 MB" style sizes for chips and file rows. */
export function formatBytes(n: number): string {
  if (!Number.isFinite(n) || n < 0) return "";
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}
