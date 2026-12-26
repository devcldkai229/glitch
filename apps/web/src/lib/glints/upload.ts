"use client";

/**
 * Glint media upload (GL-ADR-038): intent → presigned PUT straight into the
 * quarantine bucket → complete. XMLHttpRequest for progress (fetch has none).
 */

import { bffFetch, BffError } from "@/lib/bff/client";
import { UPLOAD_MAX_BYTES, UPLOAD_TYPES, type UploadInfo } from "@/lib/glints/types";

const GW = "/api/gw/publishing/v1";

export type UploadCheck = { ok: true; kind: "IMAGE" | "VIDEO" | "AUDIO" } | { ok: false; reason: "type" | "size" };

export function checkUpload(file: File): UploadCheck {
  const kind = UPLOAD_TYPES[file.type];
  if (!kind) return { ok: false, reason: "type" };
  if (file.size <= 0 || file.size > UPLOAD_MAX_BYTES[kind]) return { ok: false, reason: "size" };
  return { ok: true, kind };
}

function put(url: string, file: File, contentType: string, onProgress: (pct: number) => void, signal?: AbortSignal): Promise<void> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("PUT", url);
    xhr.setRequestHeader("Content-Type", contentType);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable) onProgress(Math.min(99, Math.round((e.loaded / e.total) * 100)));
    };
    xhr.onload = () => (xhr.status >= 200 && xhr.status < 300 ? resolve() : reject(new BffError(xhr.status, "upload_failed", "upload failed")));
    xhr.onerror = () => reject(new BffError(0, "network_error", "network error"));
    xhr.onabort = () => reject(new BffError(0, "aborted", "upload aborted"));
    signal?.addEventListener("abort", () => xhr.abort(), { once: true });
    xhr.send(file);
  });
}

/** Uploads one file; resolves with the asset (state UPLOADED, processing starts). */
export async function uploadGlintMedia(file: File, onProgress: (pct: number) => void, signal?: AbortSignal): Promise<UploadInfo> {
  const intent = await bffFetch<{ asset_id: string; upload_url: string; headers: Record<string, string> }>(`${GW}/uploads`, {
    method: "POST",
    body: { content_type: file.type, size: file.size },
  });
  onProgress(1);
  await put(intent.upload_url, file, intent.headers["Content-Type"] ?? file.type, onProgress, signal);
  const asset = await bffFetch<UploadInfo>(`${GW}/uploads/${intent.asset_id}/complete`, { method: "POST" });
  onProgress(100);
  return asset;
}
