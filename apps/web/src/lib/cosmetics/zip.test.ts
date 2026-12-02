import assert from "node:assert/strict";
import test from "node:test";
import { deflateRawSync } from "node:zlib";

import { extractEntry, readZipIndex, safePath, ZipError } from "./zip.ts";

type Spec = { name: string; data: Uint8Array; deflate?: boolean; lieSize?: number };

/** Builds a small ZIP in memory (no ZIP64, no data descriptors). */
function zip(files: Spec[]): Blob {
  const enc = new TextEncoder();
  const locals: Uint8Array[] = [];
  const cens: Uint8Array[] = [];
  let offset = 0;
  for (const f of files) {
    const name = enc.encode(f.name);
    const body = f.deflate ? new Uint8Array(deflateRawSync(f.data)) : f.data;
    const size = f.lieSize ?? f.data.length;
    const loc = new DataView(new ArrayBuffer(30));
    loc.setUint32(0, 0x04034b50, true);
    loc.setUint16(8, f.deflate ? 8 : 0, true);
    loc.setUint32(18, body.length, true);
    loc.setUint32(22, size, true);
    loc.setUint16(26, name.length, true);
    locals.push(new Uint8Array(loc.buffer), name, body);
    const cen = new DataView(new ArrayBuffer(46));
    cen.setUint32(0, 0x02014b50, true);
    cen.setUint16(10, f.deflate ? 8 : 0, true);
    cen.setUint32(20, body.length, true);
    cen.setUint32(24, size, true);
    cen.setUint16(28, name.length, true);
    cen.setUint32(42, offset, true);
    cens.push(new Uint8Array(cen.buffer), name);
    offset += 30 + name.length + body.length;
  }
  const cdSize = cens.reduce((n, c) => n + c.length, 0);
  const eocd = new DataView(new ArrayBuffer(22));
  eocd.setUint32(0, 0x06054b50, true);
  eocd.setUint16(8, files.length, true);
  eocd.setUint16(10, files.length, true);
  eocd.setUint32(12, cdSize, true);
  eocd.setUint32(16, offset, true);
  return new Blob([...locals, ...cens, new Uint8Array(eocd.buffer)] as BlobPart[]);
}

test("safePath refuses escapes and junk", () => {
  assert.equal(safePath("pack/effects/fire/a.png"), "pack/effects/fire/a.png");
  assert.equal(safePath("pack\\effects\\a.json"), "pack/effects/a.json");
  assert.equal(safePath("../evil.png"), null);
  assert.equal(safePath("a/../../evil.png"), null);
  assert.equal(safePath("/abs.png"), null);
  assert.equal(safePath("C:/x.png"), null);
  assert.equal(safePath("__MACOSX/a/._b.png"), null);
  assert.equal(safePath("dir/"), null);
});

test("index lists safe entries; extract inflates and enforces declared size", async () => {
  const json = new TextEncoder().encode(JSON.stringify({ frames: 3, frame_width: 8, frame_height: 8 }).repeat(20));
  const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3, 4]);
  const blob = zip([
    { name: "fx/effects/fire/a.json", data: json, deflate: true },
    { name: "fx/effects/fire/a.png", data: png },
    { name: "../escape.png", data: png },
    { name: "fx/bomb.json", data: json, deflate: true, lieSize: 10 },
  ]);
  const idx = await readZipIndex(blob);
  assert.deepEqual(idx.map((e) => e.path), ["fx/effects/fire/a.json", "fx/effects/fire/a.png", "fx/bomb.json"]);
  const a = await extractEntry(blob, idx[0]!);
  assert.equal(await a.text(), new TextDecoder().decode(json));
  const p = await extractEntry(blob, idx[1]!, "image/png");
  assert.deepEqual(new Uint8Array(await p.arrayBuffer()), png);
  await assert.rejects(extractEntry(blob, idx[2]!), ZipError);
});

test("non-zip input is refused", async () => {
  await assert.rejects(readZipIndex(new Blob([new Uint8Array(64)])), ZipError);
});
