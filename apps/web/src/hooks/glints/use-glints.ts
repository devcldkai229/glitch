"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient, type InfiniteData, type QueryClient } from "@tanstack/react-query";

import { bffFetch, BffError } from "@/lib/bff/client";
import type {
  Audience,
  CollectionDetail,
  CollectionKind,
  CollectionList,
  CollectionVisibility,
  CommentPage,
  Format,
  Glint,
  GlintComment,
  GlintDetail,
  GlintPage,
  Origin,
  RelayKind,
  UploadInfo,
} from "@/lib/glints/types";

const READ = "/api/bff/glints";
const GW = "/api/gw/publishing/v1";

/** A list surface: "flow", "me/glints", "users/<id>/glints", "channels/<id>/glints", … */
export type GlintSurface = string;

export const glintKeys = {
  all: ["glints"] as const,
  list: (surface: GlintSurface, mode?: FlowMode) => ["glints", "list", surface, mode ?? "latest"] as const,
  detail: (id: string) => ["glints", "detail", id] as const,
  comments: (id: string, parent?: string | null) => ["glints", "comments", id, parent ?? "top"] as const,
};

/** Flow ordering: newest first, ranked by Discovery, or people you follow. */
export type FlowMode = "latest" | "trending" | "following";

export function useGlintList(surface: GlintSurface | null, opts: { limit?: number; enabled?: boolean; mode?: FlowMode } = {}) {
  const limit = opts.limit ?? 12;
  return useInfiniteQuery({
    queryKey: glintKeys.list(surface ?? "none", opts.mode),
    enabled: Boolean(surface) && opts.enabled !== false,
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => {
      const q = new URLSearchParams({ limit: String(limit) });
      if (pageParam) q.set("cursor", pageParam);
      if (opts.mode && opts.mode !== "latest") q.set("mode", opts.mode);
      return bffFetch<GlintPage>(`${READ}/${surface}?${q}`, { signal });
    },
    getNextPageParam: (last) => last.next_cursor || undefined,
    staleTime: 30_000,
    retry: (n, err) => !(err instanceof BffError && (err.status === 404 || err.status === 403)) && n < 2,
  });
}

export function useGlint(id: string | null) {
  return useQuery({
    queryKey: glintKeys.detail(id ?? "none"),
    enabled: Boolean(id),
    queryFn: ({ signal }) => bffFetch<GlintDetail>(`${READ}/glints/${id}`, { signal }),
    staleTime: 30_000,
    retry: (n, err) => !(err instanceof BffError && err.status === 404) && n < 2,
  });
}

export function useComments(glintId: string | null, parent?: string | null) {
  return useInfiniteQuery({
    queryKey: glintKeys.comments(glintId ?? "none", parent),
    enabled: Boolean(glintId),
    initialPageParam: "",
    queryFn: ({ pageParam, signal }) => {
      const q = new URLSearchParams({ limit: "30" });
      if (pageParam) q.set("cursor", pageParam);
      if (parent) q.set("parent", parent);
      return bffFetch<CommentPage>(`${READ}/glints/${glintId}/comments?${q}`, { signal });
    },
    getNextPageParam: (last) => last.next_cursor || undefined,
    staleTime: 15_000,
  });
}

/** Replaces one Glint everywhere it is cached (lists and detail). */
export function patchGlint(qc: QueryClient, id: string, fn: (g: Glint) => Glint) {
  qc.setQueriesData<InfiniteData<GlintPage>>({ queryKey: ["glints", "list"] }, (data) =>
    data
      ? {
          ...data,
          pages: data.pages.map((p) => ({
            ...p,
            items: p.items.map((g) => (g.id === id ? fn(g) : g)),
            pinned: p.pinned.map((g) => (g.id === id ? fn(g) : g)),
          })),
        }
      : data,
  );
  qc.setQueryData<GlintDetail>(glintKeys.detail(id), (d) => (d ? { ...d, glint: fn(d.glint) } : d));
}

/** Drops one Glint from every cached list (deleted, removed, not interested). */
export function dropGlint(qc: QueryClient, id: string) {
  qc.setQueriesData<InfiniteData<GlintPage>>({ queryKey: ["glints", "list"] }, (data) =>
    data
      ? {
          ...data,
          pages: data.pages.map((p) => ({ ...p, items: p.items.filter((g) => g.id !== id), pinned: p.pinned.filter((g) => g.id !== id) })),
        }
      : data,
  );
}

export function useReact() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, key, on }: { id: string; key: string; on: boolean }) =>
      bffFetch<{ reaction_count: number }>(`${GW}/glints/${id}/reactions/${key}`, { method: on ? "PUT" : "DELETE" }),
    onMutate: ({ id, key, on }) =>
      patchGlint(qc, id, (g) => ({
        ...g,
        my_reactions: (on ? [...g.my_reactions, key] : g.my_reactions.filter((k) => k !== key)) as Glint["my_reactions"],
      })),
    onSuccess: (r, { id }) => patchGlint(qc, id, (g) => ({ ...g, reaction_count: r.reaction_count })),
    onError: () => void qc.invalidateQueries({ queryKey: glintKeys.all }),
  });
}

export function useBookmark() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, on }: { id: string; on: boolean }) => bffFetch<void>(`${GW}/glints/${id}/bookmark`, { method: on ? "PUT" : "DELETE" }),
    onMutate: ({ id, on }) => patchGlint(qc, id, (g) => ({ ...g, bookmarked: on })),
    onError: () => void qc.invalidateQueries({ queryKey: glintKeys.all }),
    onSettled: () => void qc.invalidateQueries({ queryKey: glintKeys.list("me/bookmarks") }),
  });
}

export function useVote() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, position }: { id: string; position: number }) =>
      bffFetch<Glint>(`${GW}/glints/${id}/vote`, { method: "POST", body: { position } }),
    onSuccess: (g) => patchGlint(qc, g.id, (old) => ({ ...old, poll: g.poll, my_vote: g.my_vote })),
  });
}

export function useHideGlint() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, author }: { id: string; author: boolean }) =>
      bffFetch<void>(`${GW}/glints/${id}/not-interested`, { method: "POST", body: { author } }),
    onSuccess: (_, { id }) => dropGlint(qc, id),
  });
}

export function useDeleteGlint() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => bffFetch<void>(`${GW}/glints/${id}`, { method: "DELETE" }),
    onSuccess: (_, id) => dropGlint(qc, id),
  });
}

export type PlaceSurface = { kind: "community" | "channel" | "profile"; id: string };

function placePath(s: PlaceSurface, glintId: string) {
  const seg = s.kind === "community" ? `communities/${s.id}/featured` : s.kind === "channel" ? `channels/${s.id}/pinned` : `users/${s.id}/pinned`;
  return `${GW}/${seg}/${glintId}`;
}

export function usePlace() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ surface, glintId, on }: { surface: PlaceSurface; glintId: string; on: boolean }) =>
      bffFetch<unknown>(placePath(surface, glintId), { method: on ? "PUT" : "DELETE", body: on ? { rank: 0 } : undefined }),
    onSettled: () => void qc.invalidateQueries({ queryKey: ["glints", "list"] }),
  });
}

export function useAddComment(glintId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ body, parentId }: { body: string; parentId?: string | null }) =>
      bffFetch<GlintComment>(`${GW}/glints/${glintId}/comments`, { method: "POST", body: { body, parent_id: parentId ?? null } }),
    onSuccess: (_, { parentId }) => {
      patchGlint(qc, glintId, (g) => ({ ...g, comment_count: g.comment_count + 1 }));
      void qc.invalidateQueries({ queryKey: glintKeys.comments(glintId, parentId ?? null) });
      if (parentId) void qc.invalidateQueries({ queryKey: glintKeys.comments(glintId, null) });
    },
  });
}

export function useDeleteComment(glintId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (commentId: string) => bffFetch<void>(`${GW}/comments/${commentId}`, { method: "DELETE" }),
    onSuccess: () => {
      patchGlint(qc, glintId, (g) => ({ ...g, comment_count: Math.max(0, g.comment_count - 1) }));
      void qc.invalidateQueries({ queryKey: ["glints", "comments", glintId] });
    },
  });
}

export type CreateGlintBody = {
  origin_type: Origin;
  community_id?: string;
  channel_id?: string;
  format: Format;
  title?: string;
  caption: string;
  audience: Audience;
  discoverable: boolean;
  allow_comments: boolean;
  topics: string[];
  media: { asset_id: string; alt_text?: string | null }[];
  poll_options: string[];
  publish: boolean;
  parent_glint_id?: string;
  relay_kind?: RelayKind;
  allow_relay?: boolean;
  allow_remix?: boolean;
  expires_at?: string;
  cta?: { type: "VOICE_CHANNEL"; target_id: string };
};

export function useCreateGlint() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateGlintBody) => bffFetch<Glint>(`${GW}/glints`, { method: "POST", body }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["glints", "list"] }),
  });
}

export function usePublishGlint() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (g: Pick<Glint, "id" | "version">) =>
      bffFetch<Glint>(`${GW}/glints/${g.id}/publish`, { method: "POST", headers: { "If-Match": String(g.version) } }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["glints", "list"] }),
  });
}

/** Polls an upload until it is READY / FAILED / REJECTED. */
export async function getUpload(assetId: string, signal?: AbortSignal) {
  return bffFetch<UploadInfo>(`${GW}/uploads/${assetId}`, { signal });
}

// ---------------------------------------------------------------------------
// Collections (Collab, Trail)

export const collectionKeys = {
  all: ["glint-collections"] as const,
  one: (id: string) => ["glint-collections", "one", id] as const,
  mine: ["glint-collections", "mine"] as const,
  user: (id: string) => ["glint-collections", "user", id] as const,
};

export function useCollection(id: string | null) {
  return useQuery({
    queryKey: collectionKeys.one(id ?? "none"),
    enabled: Boolean(id),
    queryFn: ({ signal }) => bffFetch<CollectionDetail>(`${READ}/collections/${id}`, { signal }),
    staleTime: 15_000,
    retry: (n, err) => !(err instanceof BffError && err.status === 404) && n < 2,
  });
}

export function useMyCollections(enabled = true) {
  return useQuery({
    queryKey: collectionKeys.mine,
    enabled,
    queryFn: ({ signal }) => bffFetch<CollectionList>(`${READ}/me/collections`, { signal }),
    staleTime: 15_000,
  });
}

export function useUserCollections(userId: string | null) {
  return useQuery({
    queryKey: collectionKeys.user(userId ?? "none"),
    enabled: Boolean(userId),
    queryFn: ({ signal }) => bffFetch<CollectionList>(`${READ}/users/${userId}/collections`, { signal }),
    staleTime: 30_000,
  });
}

/** One collection write; every success refreshes the collection caches. */
export function useCollectionAction() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (a: { method: "POST" | "PATCH" | "DELETE"; path: string; body?: unknown; version?: number }) =>
      bffFetch<unknown>(`${GW}/collections${a.path}`, {
        method: a.method,
        body: a.body,
        headers: a.version !== undefined ? { "If-Match": String(a.version) } : undefined,
      }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: collectionKeys.all }),
  });
}

export function useCreateCollection() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: { kind: CollectionKind; title: string; description: string; visibility: CollectionVisibility }) =>
      bffFetch<CollectionDetail>(`${GW}/collections`, { method: "POST", body }),
    onSuccess: () => void qc.invalidateQueries({ queryKey: collectionKeys.all }),
  });
}
