/**
 * Attachment upload: intent (#23) -> presigned PUT straight to object storage
 * -> complete (#24). The BFF only sees the two small calls; the file bytes
 * never pass through it.
 */
import { useQuery } from "@tanstack/react-query";
import { messaging } from "./bff";
import { attachmentType, safeFileName } from "./upload-policy";

export type PickedFile = { uri: string; name?: string | null; mimeType?: string | null; size?: number | null };
export type ReadyFile = { uri: string; name: string; type: string; size: number };

export class UploadError extends Error {
  constructor(readonly code: "type" | "size" | "upload") {
    super(code);
  }
}

/** Checks the type and reads the size when the picker did not give one. */
export async function prepare(file: PickedFile): Promise<ReadyFile> {
  const type = attachmentType(file.name ?? file.uri, file.mimeType);
  if (!type) throw new UploadError("type");
  let size = file.size ?? 0;
  if (!size) {
    const blob = await (await fetch(file.uri)).blob();
    size = blob.size;
  }
  if (!size) throw new UploadError("size");
  return { uri: file.uri, name: safeFileName(file.name, type), type, size };
}

/** Uploads one file to a channel and resolves with the asset id to attach. */
export async function uploadAttachment(channelId: string, file: ReadyFile, signal?: AbortSignal): Promise<string> {
  const intent = await messaging.uploadIntent(channelId, { name: file.name, type: file.type, size: file.size });
  const blob = await (await fetch(file.uri)).blob();
  const res = await fetch(intent.upload_url, {
    method: "PUT",
    // The signature binds Content-Type; Content-Length comes from the blob.
    headers: { "Content-Type": String(intent.headers["Content-Type"] ?? file.type) },
    body: blob,
    signal,
  });
  if (!res.ok) throw new UploadError("upload");
  await messaging.completeUpload(intent.asset_id);
  return intent.asset_id;
}

/** Short-lived download URL for an attachment, cached until shortly before it expires. */
export function useAttachmentUrl(assetId: string, enabled = true) {
  return useQuery({
    queryKey: ["attachment", assetId],
    queryFn: () => messaging.attachmentUrl(assetId),
    enabled,
    // Fresh until a minute before the presigned URL expires.
    staleTime: (q) => (q.state.data ? Math.max(0, new Date(q.state.data.expires_at).getTime() - Date.now() - 60_000) : 0),
    gcTime: 10 * 60_000,
    retry: 1,
  });
}
