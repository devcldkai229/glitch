"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { cosmeticsKeys } from "@/hooks/cosmetics/use-cosmetics";
import { BffError, bffFetch } from "@/lib/bff/client";
import type { ImportMeta } from "@/lib/cosmetics/import-parse";
import type { Bilingual, Price, RenderSpec, SlotKey } from "@/lib/cosmetics/types";

/** Designer Studio data (GL-ADR-035). The server checks the designer role on every call. */

const GW = "/api/gw/cosmetics/v1/designer";

export type DesignStatus = "DRAFT" | "PUBLISHED" | "RETIRED" | "REVOKED";

export type LibraryAsset = {
  id: string;
  key: string;
  name: string;
  family: string;
  width: number;
  height: number;
  frame_w: number;
  frame_h: number;
  frame_count: number;
  loop: boolean;
  bytes: number;
  license: string;
  attribution: string;
  source_path: string;
  created_at: string;
  created?: boolean;
};

export type DesignerItem = {
  slug: string;
  kind: string;
  slots: SlotKey[];
  collection: string;
  rarity: "COMMON" | "RARE" | "EPIC" | "LEGENDARY";
  name: Bilingual;
  status: DesignStatus;
  revision: number;
  render: RenderSpec;
  version: number;
  updated_at: string;
};

export type DesignerCollection = {
  slug: string;
  theme: string;
  colors: string[];
  status: DesignStatus;
  version: number;
  name: Bilingual;
  description: Bilingual;
};

export type DesignerPack = {
  slug: string;
  collection: string;
  slots: Partial<Record<SlotKey, string>>;
  status: DesignStatus;
  version: number;
  name: Bilingual;
  description: Bilingual;
  price: Price | null;
};

export type Workspace = { collections: DesignerCollection[]; items: DesignerItem[]; sets: DesignerPack[] };

export const designerKeys = {
  me: ["designer", "me"] as const,
  workspace: ["designer", "workspace"] as const,
  assets: (q: string, family: string) => ["designer", "assets", q, family] as const,
};

/** Whether the signed-in user holds the designer role (drives the nav entry only). */
export function useDesignerMe() {
  return useQuery({
    queryKey: designerKeys.me,
    queryFn: ({ signal }) => bffFetch<{ designer: boolean }>(`${GW}/me`, { signal }),
    staleTime: 5 * 60_000,
    retry: false,
    select: (d) => d.designer,
  });
}

export function useWorkspace(enabled = true) {
  return useQuery({
    queryKey: designerKeys.workspace,
    queryFn: ({ signal }) => bffFetch<Workspace>(`${GW}/workspace`, { signal }),
    staleTime: 15_000,
    enabled,
  });
}

export function useLibrary(q: string, family: string, enabled = true) {
  return useInfiniteQuery({
    queryKey: designerKeys.assets(q, family),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => {
      const p = new URLSearchParams({ limit: "60" });
      if (q) p.set("q", q);
      if (family) p.set("family", family);
      if (pageParam) p.set("cursor", pageParam);
      return bffFetch<{ items: LibraryAsset[]; next: string | null }>(`${GW}/assets?${p}`, { signal });
    },
    getNextPageParam: (last) => last.next ?? undefined,
    staleTime: 30_000,
    enabled,
  });
}

/** Upload one sheet (multipart through the binary BFF route). */
export async function uploadAsset(png: Blob, meta: ImportMeta, signal?: AbortSignal): Promise<LibraryAsset> {
  const form = new FormData();
  form.set("meta", JSON.stringify(meta));
  form.set("png", png, "sheet.png");
  const res = await fetch("/api/cosmetics/designer/assets", { method: "POST", body: form, signal, credentials: "same-origin" });
  const body = (await res.json().catch(() => ({}))) as LibraryAsset & { error?: string; message?: string };
  if (!res.ok) {
    const retryAfter = Number(res.headers.get("retry-after") ?? "0");
    throw new BffError(res.status, body.error ?? "upload_failed", body.message ?? "Upload failed", { retryAfter });
  }
  return body;
}

/** Spacing between upload starts shared by every import worker (≈4/s, under the 5/s server budget). */
const UPLOAD_SPACING_MS = 250;
let nextSlot = 0;

async function paced(signal?: AbortSignal) {
  const now = Date.now();
  const at = Math.max(now, nextSlot);
  nextSlot = at + UPLOAD_SPACING_MS;
  if (at > now) await sleep(at - now, signal);
}

function sleep(ms: number, signal?: AbortSignal) {
  return new Promise<void>((resolve) => {
    const id = setTimeout(resolve, ms);
    signal?.addEventListener("abort", () => {
      clearTimeout(id);
      resolve();
    });
  });
}

/**
 * Upload with pacing and polite retries: uploads start at most ≈4/s; the
 * upload rate limit (429) and a briefly busy service (503) wait Retry-After
 * (at least 1 s, growing) and try again; other errors fail at once.
 */
export async function uploadAssetWithRetry(png: Blob, meta: ImportMeta, signal?: AbortSignal, attempts = 10): Promise<LibraryAsset> {
  for (let i = 1; ; i++) {
    await paced(signal);
    try {
      return await uploadAsset(png, meta, signal);
    } catch (e) {
      const retryable = e instanceof BffError && (e.status === 429 || e.status === 503);
      if (!retryable || i >= attempts || signal?.aborted) throw e;
      const after = Number((e as BffError).details.retryAfter) || 0;
      await sleep(Math.min(20_000, Math.max(after * 1000, 1000 * i)), signal);
    }
  }
}

function useSave<TIn, TOut>(fn: (input: TIn) => Promise<TOut>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: designerKeys.workspace });
      void qc.invalidateQueries({ queryKey: cosmeticsKeys.catalog });
    },
  });
}

export type ItemDraft = {
  slug?: string;
  slot: SlotKey;
  collection: string;
  rarity: DesignerItem["rarity"];
  name: Bilingual;
  render: RenderSpec;
  expected_version: number;
};

export function useSaveItem() {
  return useSave(({ slug, ...body }: ItemDraft) =>
    bffFetch<DesignerItem>(slug ? `${GW}/items/${encodeURIComponent(slug)}` : `${GW}/items`, { method: slug ? "PUT" : "POST", body }),
  );
}

export type CollectionDraft = {
  slug?: string;
  theme: string;
  name: Bilingual;
  description: Bilingual;
  colors: string[];
  expected_version: number;
};

export function useSaveCollection() {
  return useSave(({ slug, ...body }: CollectionDraft) =>
    bffFetch<DesignerCollection>(slug ? `${GW}/collections/${encodeURIComponent(slug)}` : `${GW}/collections`, {
      method: slug ? "PUT" : "POST",
      body,
    }),
  );
}

export type PackDraft = {
  slug?: string;
  collection: string;
  name: Bilingual;
  description: Bilingual;
  slots: Partial<Record<SlotKey, string>>;
  price: Price | null;
  expected_version: number;
};

export function useSavePack() {
  return useSave(({ slug, collection, ...body }: PackDraft) =>
    bffFetch<DesignerPack>(
      slug ? `${GW}/sets/${encodeURIComponent(slug)}` : `${GW}/collections/${encodeURIComponent(collection)}/sets`,
      { method: slug ? "PUT" : "POST", body: { ...body, collection } },
    ),
  );
}

export function usePublish() {
  return useSave(({ slug, expected_version }: { slug: string; expected_version: number }) =>
    bffFetch<{ items: number; sets: number }>(`${GW}/collections/${encodeURIComponent(slug)}/publish`, {
      method: "POST",
      body: { expected_version },
    }),
  );
}

/** Takes one published (or retired) pack off the Shop, back to a draft to edit. */
export function useUnpublishPack() {
  return useSave(({ slug, expected_version }: { slug: string; expected_version: number }) =>
    bffFetch<DesignerPack>(`${GW}/sets/${encodeURIComponent(slug)}/unpublish`, { method: "POST", body: { expected_version } }),
  );
}

export function useRetire() {
  return useSave(({ slug, expected_version }: { slug: string; expected_version: number }) =>
    bffFetch<null>(`${GW}/collections/${encodeURIComponent(slug)}/retire`, { method: "POST", body: { expected_version } }),
  );
}

// ---- Live gift effects (GL-ADR-042): designer-made, listed in simulated Flares ----

export type GiftTier = "SMALL" | "MEDIUM" | "LARGE" | "EPIC";

export type DesignerGiftEffect = {
  item_id: string;
  slug: string;
  status: DesignStatus;
  rarity: DesignerItem["rarity"];
  name: Bilingual;
  revision: number;
  render: RenderSpec;
  /** Flares credits (simulated, 1..100000). */
  price: number;
  tier: GiftTier;
  version: number;
  updated_at: string;
};

export type GiftEffectDraft = {
  slug?: string;
  rarity: DesignerItem["rarity"];
  name: Bilingual;
  render: RenderSpec;
  price: number;
  tier: GiftTier;
  expected_version: number;
};

const giftEffectsKey = ["designer", "gift-effects"] as const;

export function useDesignerGiftEffects(enabled = true) {
  return useQuery({
    queryKey: giftEffectsKey,
    enabled,
    queryFn: ({ signal }) => bffFetch<{ items: DesignerGiftEffect[] }>(`${GW}/gift-effects`, { signal }),
    staleTime: 30_000,
  });
}

function useGiftSave<V>(fn: (v: V) => Promise<DesignerGiftEffect>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: () => void qc.invalidateQueries({ queryKey: giftEffectsKey }),
  });
}

export function useSaveGiftEffect() {
  return useGiftSave(({ slug, ...body }: GiftEffectDraft) =>
    bffFetch<DesignerGiftEffect>(slug ? `${GW}/gift-effects/${encodeURIComponent(slug)}` : `${GW}/gift-effects`, {
      method: slug ? "PUT" : "POST",
      body,
    }),
  );
}

export function useGiftEffectStatus() {
  return useGiftSave(({ slug, action, expected_version }: { slug: string; action: "publish" | "retire"; expected_version: number }) =>
    bffFetch<DesignerGiftEffect>(`${GW}/gift-effects/${encodeURIComponent(slug)}/${action}`, { method: "POST", body: { expected_version } }),
  );
}

// ---- SVGA animations (Live gift effects) ----

export type Animation = {
  id: string;
  key: string;
  name: string;
  format: "SVGA" | "VIDEO";
  bytes: number;
  width: number;
  height: number;
  fps: number;
  frames: number;
  duration_ms: number;
  has_audio: boolean;
  license: string;
  attribution: string;
  created_at: string;
  created?: boolean;
};

const animationsKey = ["designer", "animations"] as const;

export function useAnimations(enabled = true) {
  return useQuery({
    queryKey: animationsKey,
    enabled,
    queryFn: ({ signal }) => bffFetch<{ items: Animation[] }>(`${GW}/animations`, { signal }),
    staleTime: 30_000,
  });
}

/** Upload one .svga (<= 16 MB) through the binary route; Cosmetics checks the file. */
export function useUploadAnimation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (v: { file: File; name: string; license: string; attribution: string }) => {
      const form = new FormData();
      form.set("meta", JSON.stringify({ name: v.name, license: v.license, attribution: v.attribution }));
      // A transparent WebM goes as `video` (Cosmetics transcodes it); an SVGA as `svga`.
      form.set(/\.webm$/i.test(v.file.name) || v.file.type === "video/webm" ? "video" : "svga", v.file, v.file.name);
      const res = await fetch("/api/cosmetics/designer/animations", { method: "POST", body: form, credentials: "same-origin" });
      const body = (await res.json().catch(() => ({}))) as Animation & { error?: string; message?: string };
      if (!res.ok) throw new BffError(res.status, body.error ?? "upload_failed", body.message ?? "Upload failed");
      return body;
    },
    onSuccess: () => void qc.invalidateQueries({ queryKey: animationsKey }),
  });
}
