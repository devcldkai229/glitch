/**
 * Minimal, safe ZIP reader for Designer Studio imports (GL-ADR-035). Reads
 * the central directory only, then extracts single entries on demand with the
 * platform's DecompressionStream ("deflate-raw"), so a large pack never sits
 * in memory as a whole. Leaf module (node --test).
 *
 * Refuses: ZIP64, encryption, methods other than stored/deflate, paths that
 * escape the archive (zip-slip), entries larger than MAX_ENTRY_BYTES and
 * archives with more than MAX_ENTRIES entries (zip bombs). An extracted entry
 * is cut off as soon as it exceeds its declared size.
 */

export const MAX_ENTRIES = 20_000;
export const MAX_ENTRY_BYTES = 16 * 1024 * 1024;

export class ZipError extends Error {}

export type ZipEntry = {
  /** Normalised path inside the archive ("a/b/c.png"). */
  path: string;
  method: number;
  compressedSize: number;
  size: number;
  localHeaderOffset: number;
};

const EOCD_SIG = 0x06054b50;
const CEN_SIG = 0x02014b50;
const LOC_SIG = 0x04034b50;

/** Archive path → safe relative path, or null for anything to skip or refuse. */
export function safePath(raw: string): string | null {
  const p = raw.replace(/\\/g, "/");
  if (p.endsWith("/")) return null; // directory
  if (p.startsWith("/") || /^[a-zA-Z]:/.test(p)) return null;
  const parts = p.split("/").filter((x) => x !== "" && x !== ".");
  if (parts.some((x) => x === "..")) return null;
  if (parts[0] === "__MACOSX" || parts.some((x) => x.startsWith("._") || x === ".DS_Store")) return null;
  return parts.join("/") || null;
}

async function bytes(blob: Blob, start: number, end: number): Promise<DataView> {
  return new DataView(await blob.slice(start, end).arrayBuffer());
}

/** List the files of an archive (central directory only; no data is read). */
export async function readZipIndex(blob: Blob): Promise<ZipEntry[]> {
  const tailLen = Math.min(blob.size, 22 + 0xffff);
  const tail = await bytes(blob, blob.size - tailLen, blob.size);
  let eocd = -1;
  for (let i = tail.byteLength - 22; i >= 0; i--) {
    if (tail.getUint32(i, true) === EOCD_SIG) {
      eocd = i;
      break;
    }
  }
  if (eocd < 0) throw new ZipError("not a ZIP archive");
  const count = tail.getUint16(eocd + 10, true);
  const cdSize = tail.getUint32(eocd + 12, true);
  const cdOffset = tail.getUint32(eocd + 16, true);
  if (count === 0xffff || cdOffset === 0xffffffff) throw new ZipError("ZIP64 archives are not supported");
  if (count > MAX_ENTRIES) throw new ZipError("too many files in the archive");
  if (cdOffset + cdSize > blob.size) throw new ZipError("corrupt central directory");
  const cd = await bytes(blob, cdOffset, cdOffset + cdSize);
  const dec = new TextDecoder();
  const out: ZipEntry[] = [];
  let at = 0;
  for (let n = 0; n < count; n++) {
    if (at + 46 > cd.byteLength || cd.getUint32(at, true) !== CEN_SIG) throw new ZipError("corrupt central directory");
    const flags = cd.getUint16(at + 8, true);
    const method = cd.getUint16(at + 10, true);
    const compressedSize = cd.getUint32(at + 20, true);
    const size = cd.getUint32(at + 24, true);
    const nameLen = cd.getUint16(at + 28, true);
    const extraLen = cd.getUint16(at + 30, true);
    const commentLen = cd.getUint16(at + 32, true);
    const localHeaderOffset = cd.getUint32(at + 42, true);
    const name = dec.decode(new Uint8Array(cd.buffer, cd.byteOffset + at + 46, nameLen));
    at += 46 + nameLen + extraLen + commentLen;
    const path = safePath(name);
    if (!path) continue;
    if (flags & 1) continue; // encrypted: skipped
    if (method !== 0 && method !== 8) continue;
    if (size > MAX_ENTRY_BYTES || compressedSize > MAX_ENTRY_BYTES) continue;
    out.push({ path, method, compressedSize, size, localHeaderOffset });
  }
  return out;
}

/** Extract one entry as a Blob (bounded by its declared size). */
export async function extractEntry(blob: Blob, e: ZipEntry, type = ""): Promise<Blob> {
  const head = await bytes(blob, e.localHeaderOffset, e.localHeaderOffset + 30);
  if (head.getUint32(0, true) !== LOC_SIG) throw new ZipError(`corrupt entry ${e.path}`);
  const start = e.localHeaderOffset + 30 + head.getUint16(26, true) + head.getUint16(28, true);
  const raw = blob.slice(start, start + e.compressedSize);
  if (e.method === 0) return new Blob([raw], { type });
  const reader = raw.stream().pipeThrough(new DecompressionStream("deflate-raw")).getReader();
  const chunks: Uint8Array[] = [];
  let total = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    total += value.byteLength;
    if (total > e.size || total > MAX_ENTRY_BYTES) {
      await reader.cancel();
      throw new ZipError(`entry ${e.path} is larger than declared`);
    }
    chunks.push(value);
  }
  return new Blob(chunks as BlobPart[], { type });
}
