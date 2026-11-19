/**
 * Attachment upload (#23 → presigned PUT → #24). The file goes straight from
 * the browser to object storage; the BFF only sees the small intent and
 * complete calls. XMLHttpRequest is used for upload progress (fetch has none).
 */

import { MessagingError } from "./errors";
import { messagingApi } from "./live-client";

/** Types the server accepts (domain/asset policy). */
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

export function attachmentTypeAllowed(type: string): boolean {
  return (ATTACHMENT_TYPES as readonly string[]).includes(type);
}

function put(url: string, file: File, contentType: string, onProgress: (pct: number) => void, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    // The signature binds Content-Type; the browser sets Content-Length itself.
    xhr.setRequestHeader("Content-Type", contentType);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(Math.min(99, Math.round((e.loaded / e.total) * 100)));
    };
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new MessagingError(xhr.status, "upload_failed", "upload failed")));
    xhr.onerror = () => reject(new MessagingError(0, "network_error", "network error"));
    xhr.onabort = () => reject(new MessagingError(0, "aborted", "upload aborted"));
    signal?.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(file);
  });
}

/** Uploads one file to a channel; resolves with the asset id to attach. */
export async function uploadAttachment(
  channelId: string,
  file: File,
  onProgress: (pct: number) => void,
  signal?: AbortSignal,
): Promise<string> {
  const type = file.type || "application/octet-stream";
  const intent = await messagingApi.uploadIntent(channelId, { name: file.name, type, size: file.size });
  onProgress(1);
  await put(intent.upload_url, file, intent.headers["Content-Type"], onProgress, signal);
  await messagingApi.completeUpload(intent.asset_id);
  onProgress(100);
  return intent.asset_id;
}
