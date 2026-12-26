"use client";

import { useMemo, useRef, useState } from "react";
import { Reorder, useDragControls, useReducedMotion } from "motion/react";
import Link from "next/link";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Archive,
  GripVertical,
  Plus,
  RotateCcw,
  Trash2,
} from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { Button, buttonVariants } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import type {
  ChannelFormDraft,
  ChannelNode,
  ChannelType,
  ChannelVisibility,
  CommunityWorld,
} from "@/data/community/types";
import { useCommunityAccessToken } from "@/hooks/use-community-access-token";
import { useLiveCommunityGate } from "@/hooks/use-live-community-gate";
import { workspaceHydrateQueryKey } from "@/hooks/use-workspace-hydrate";
import { IdentityApiError } from "@/lib/api/errors";
import { getCommunityClient } from "@/lib/community/community-client";
import {
  channelDetailToNode,
  channelTreeToView,
} from "@/lib/community/mappers";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { slugFromName } from "@/lib/community/slug";
import { cn } from "@/lib/utils";
import { useT } from "@/i18n/provider";
import { quotaMessage } from "@/lib/messaging/quota";

const HEAD = "category:";
const NONE = "none";

const emptyDraft = (categoryId: string | null): ChannelFormDraft => ({
  name: "",
  slug: "",
  channelType: "TEXT",
  categoryId,
  topic: "",
  visibility: "INHERIT",
  slowmodeSeconds: 0,
  nsfw: false,
  retentionDays: null,
});

export function LiveManageView({ community }: { community: CommunityWorld }) {
  const t = useT();
  const { accessToken } = useCommunityAccessToken();
  const { can } = useLiveCommunityGate();
  const queryClient = useQueryClient();
  const allowed = can("MANAGE_CHANNELS");

  const [catName, setCatName] = useState("");
  const [catVersions, setCatVersions] = useState<Record<string, number>>({});
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<ChannelNode | null>(null);
  const [draft, setDraft] = useState<ChannelFormDraft>(emptyDraft(null));
  const [notice, setNotice] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const treeQ = useQuery({
    queryKey: [...communityQueryKeys.workspace(community.id), "channels"],
    queryFn: async () => {
      if (!accessToken) throw new Error(t("common.sessionExpired"));
      return getCommunityClient().listChannels(accessToken, community.id);
    },
    enabled: Boolean(accessToken) && allowed,
  });

  const { categories, channels } = useMemo(() => {
    if (!treeQ.data) return { categories: [], channels: [] as ChannelNode[] };
    return channelTreeToView(treeQ.data, community.id);
  }, [treeQ.data, community.id]);

  const sortedChannels = useMemo(
    () =>
      [...channels]
        .filter((c) => c.state !== "DELETED")
        .sort((a, b) => a.position - b.position),
    [channels],
  );

  // One flat drag list: category headers are items too, so a channel dropped under another
  // header moves to that category. The channel tree is cached in Community and only
  // invalidated by the outbox relay, so a refetch right after a move can still return the old
  // order: the local order is shown while the server still returns the order it was made from
  // (`base`), and is dropped as soon as the server order changes.
  const versions = useRef<Record<string, number>>({});
  const byId = useMemo(() => new Map(sortedChannels.map((c) => [c.id, c])), [sortedChannels]);
  const headers = useMemo(
    () =>
      new Map<string, { categoryId: string | null; name: string }>([
        [HEAD + NONE, { categoryId: null, name: t("workspace.uncategorized") }],
        ...categories.map((c) => [HEAD + c.id, { categoryId: c.id as string | null, name: c.name }] as const),
      ]),
    [categories, t],
  );
  const serverFlat = useMemo(() => {
    const out: string[] = [];
    for (const [key, h] of headers) {
      out.push(key);
      for (const c of sortedChannels) if ((c.categoryId ?? null) === h.categoryId) out.push(c.id);
    }
    return out;
  }, [headers, sortedChannels]);
  const [localFlat, setLocalFlat] = useState<{ ids: string[]; base: string } | null>(null);
  const latestFlat = useRef<{ ids: string[]; base: string } | null>(null);
  const flat = localFlat && localFlat.base === serverFlat.join() ? localFlat.ids : serverFlat;

  function currentFlat() {
    const l = latestFlat.current;
    return l && l.base === serverFlat.join() ? l.ids : serverFlat;
  }

  function setFlat(ids: string[] | null) {
    latestFlat.current = ids ? { ids, base: serverFlat.join() } : null;
    setLocalFlat(latestFlat.current);
  }

  /** Category and neighbours of id in a flat list: the nearest header above decides the category. */
  function placeOf(ids: string[], id: string) {
    const i = ids.indexOf(id);
    let categoryId: string | null = null;
    for (let k = i - 1; k >= 0; k--) {
      const h = headers.get(ids[k]);
      if (h) {
        categoryId = h.categoryId;
        break;
      }
    }
    const prev = i > 0 && !headers.has(ids[i - 1]) ? ids[i - 1] : null;
    const next = i + 1 < ids.length && !headers.has(ids[i + 1]) ? ids[i + 1] : null;
    return { categoryId, prev, next };
  }

  /** Persist ch's new place: the server puts it at the midpoint of its new neighbours. */
  function commitMove(ch: ChannelNode, next?: string[]) {
    const ids = next ?? currentFlat();
    if (!accessToken || !ids.includes(ch.id)) return;
    const to = placeOf(ids, ch.id);
    const from = placeOf(serverFlat, ch.id);
    if (to.categoryId === from.categoryId && to.prev === from.prev && to.next === from.next) {
      setFlat(null);
      return;
    }
    const token = accessToken;
    const crossed = to.categoryId !== from.categoryId;
    void run(async () => {
      const ver = await channelVersion(ch.id, ch.version);
      const moved = await getCommunityClient().moveChannel(
        token,
        ch.id,
        { category_id: to.categoryId, before_id: to.prev, after_id: to.next },
        ver,
      );
      versions.current[ch.id] = moved.version;
    }, crossed ? t("manage.done.categoryUpdated") : t("manage.done.channelMoved")).then((ok) => {
      if (!ok) {
        setFlat(null);
        return;
      }
      // The sidebar and this list refetched before the relay cleared the cache; ask again.
      window.setTimeout(() => void invalidate(), 1500);
    });
  }

  function stepMove(ch: ChannelNode, dir: -1 | 1) {
    const ids = [...currentFlat()];
    const i = ids.indexOf(ch.id);
    const j = i + dir;
    // Index 0 is the uncategorized header; nothing goes above it.
    if (i < 0 || j < 1 || j >= ids.length) return;
    [ids[i], ids[j]] = [ids[j], ids[i]];
    setFlat(ids);
    commitMove(ch, ids);
  }

  async function invalidate() {
    void queryClient.invalidateQueries({
      queryKey: workspaceHydrateQueryKey(community.slug),
    });
    void queryClient.invalidateQueries({
      queryKey: communityQueryKeys.workspace(community.id),
    });
    await treeQ.refetch();
  }

  async function run(fn: () => Promise<void>, ok: string): Promise<boolean> {
    if (!accessToken) return false;
    setBusy(true);
    setNotice(null);
    try {
      await fn();
      setNotice(ok);
      await invalidate();
      return true;
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(
        e?.code === "QUOTA_EXCEEDED"
          ? quotaMessage(t, e)
          : e?.status === 503
            ? t("quota.unavailable")
            : e?.status === 409 || e?.status === 412
              ? t("manage.conflict")
              : t("manage.failed"),
      );
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function channelVersion(channelId: string, fallback: number) {
    // A move answers with the new version; the cached tree may still carry the old one.
    const known = Math.max(versions.current[channelId] ?? 0, fallback);
    if (!accessToken) return known;
    if (known > 0) return known;
    const detail = await getCommunityClient().getChannel(
      accessToken,
      channelId,
    );
    return detail.version;
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center text-sm text-glitch-muted">
        {t("manage.signIn")}
      </div>
    );
  }
  if (!allowed) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          {t("manage.title")}
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          {t("manage.noAccess")}
        </p>
        <Link
          href={`/app/communities/${community.slug}/overview`}
          className={cn(buttonVariants({ variant: "link" }), "mt-4 text-glitch-accent")}
        >
          {t("manage.backToOverview")}
        </Link>
      </div>
    );
  }

  if (treeQ.isLoading) {
    return (
      <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
        {t("manage.loading")}
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        {t("manage.heading")}
      </h1>
      <p className="mt-1 text-sm text-glitch-muted">
        {t("manage.subtitle")}
      </p>
      {notice ? (
        <p className="mt-3 rounded-lg border border-glitch-border/70 px-3 py-2 text-xs text-glitch-muted">
          {notice}
        </p>
      ) : null}

      <section className="mt-8">
        <h2 className="font-display text-lg font-semibold text-glitch-text">
          {t("manage.categories")}
        </h2>
        <div className="mt-3 flex gap-2">
          <Input
            value={catName}
            onChange={(e) => setCatName(e.target.value)}
            placeholder={t("manage.newCategory")}
            aria-label={t("manage.newCategory")}
          />
          <Button
            type="button"
            disabled={busy || !catName.trim()}
            onClick={() =>
              void run(async () => {
                const created = await getCommunityClient().createCategory(
                  accessToken,
                  community.id,
                  { name: catName.trim() },
                );
                setCatVersions((m) => ({
                  ...m,
                  [created.id]: created.version,
                }));
                setCatName("");
              }, t("manage.done.categoryCreated"))
            }
          >
            <Plus className="size-4" />
            {t("manage.add")}
          </Button>
        </div>
        <ul className="mt-4 space-y-2">
          {categories.map((cat) => (
            <li
              key={cat.id}
              className="flex flex-wrap items-center gap-2 rounded-lg border border-glitch-border/70 px-3 py-2"
            >
              <Input
                className="h-8 max-w-xs"
                defaultValue={cat.name}
                disabled={busy}
                onBlur={(e) => {
                  const name = e.target.value.trim();
                  if (!name || name === cat.name) return;
                  const ver = catVersions[cat.id] ?? cat.version;
                  if (ver == null) {
                    setNotice(t("manage.staleCategory"));
                    return;
                  }
                  void run(async () => {
                    const updated = await getCommunityClient().patchCategory(
                      accessToken,
                      community.id,
                      cat.id,
                      { name },
                      ver,
                    );
                    setCatVersions((m) => ({
                      ...m,
                      [updated.id]: updated.version,
                    }));
                  }, t("manage.done.categoryRenamed"));
                }}
                aria-label={t("manage.rename", { name: cat.name })}
              />
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="border-glitch-border"
                disabled={busy}
                onClick={() => {
                  setEditing(null);
                  setDraft(emptyDraft(cat.id));
                  setFormOpen(true);
                }}
              >
                {t("manage.addChannel")}
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                disabled={busy}
                onClick={() =>
                  void run(
                    () =>
                      getCommunityClient().archiveCategory(
                        accessToken,
                        community.id,
                        cat.id,
                      ),
                    t("manage.done.categoryArchived"),
                  )
                }
              >
                {t("manage.archive")}
              </Button>
            </li>
          ))}
        </ul>
      </section>

      <section className="mt-10">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            {t("manage.channels")}
          </h2>
          <Button
            type="button"
            size="sm"
            disabled={busy}
            onClick={() => {
              setEditing(null);
              setDraft(emptyDraft(null));
              setFormOpen(true);
            }}
          >
            <Plus className="size-4" />
            {t("manage.createChannel")}
          </Button>
        </div>
        <p className="mb-3 text-xs text-glitch-muted">{t("manage.reorderHint")}</p>
        <Reorder.Group
          as="ul"
          axis="y"
          values={flat}
          onReorder={(ids: string[]) => {
            // The uncategorized header stays first.
            if (ids[0] !== HEAD + NONE) return;
            setFlat(ids);
          }}
          className="space-y-2"
        >
          {flat.map((id) => {
            const header = headers.get(id);
            if (header) {
              return (
                <Reorder.Item
                  key={id}
                  as="li"
                  value={id}
                  dragListener={false}
                  className="px-1 pt-3 text-[11px] font-semibold tracking-wider text-glitch-muted uppercase first:pt-0"
                >
                  {header.name}
                </Reorder.Item>
              );
            }
            const ch = byId.get(id);
            if (!ch) return null;
            return (
            <DraggableChannelRow
              key={ch.id}
              value={ch.id}
              disabled={busy}
              label={t("manage.dragHandle", { name: ch.name })}
              onDrop={() => commitMove(ch)}
              onStep={(dir) => stepMove(ch, dir)}
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium text-glitch-text">#{ch.name}</span>
                  <StatusBadge>{t(`manage.types.${ch.channelType}`)}</StatusBadge>
                  <StatusBadge>{t(`manage.visibilities.${ch.visibility}`)}</StatusBadge>
                  {ch.state === "ARCHIVED" ? (
                    <StatusBadge tone="warn">{t("manage.archived")}</StatusBadge>
                  ) : null}
                </div>
                <p className="truncate text-xs text-glitch-muted">
                  {ch.topic || t("manage.noTopic")}
                </p>
              </div>
              <div className="flex flex-wrap gap-1">
                <select
                  className="h-7 rounded-md border border-glitch-border bg-glitch-bg px-1 text-xs text-glitch-text"
                  value={ch.categoryId ?? ""}
                  aria-label={t("manage.moveToCategory")}
                  disabled={busy}
                  onChange={(e) => {
                    const categoryId = e.target.value || null;
                    void run(async () => {
                      const ver = await channelVersion(ch.id, ch.version);
                      await getCommunityClient().moveChannel(
                        accessToken,
                        ch.id,
                        { category_id: categoryId },
                        ver,
                      );
                    }, t("manage.done.categoryUpdated"));
                  }}
                >
                  <option value="">{t("workspace.uncategorized")}</option>
                  {categories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={busy}
                  onClick={() => {
                    setEditing(ch);
                    setDraft({
                      name: ch.name,
                      slug: ch.slug,
                      channelType: ch.channelType,
                      categoryId: ch.categoryId,
                      topic: ch.topic,
                      visibility: ch.visibility,
                      slowmodeSeconds: ch.slowmodeSeconds,
                      nsfw: ch.nsfw,
                      retentionDays: ch.retentionDays,
                      userLimit: ch.userLimit ?? null,
                    });
                    setFormOpen(true);
                  }}
                >
                  {t("manage.edit")}
                </Button>
                {ch.state === "ARCHIVED" ? (
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    className="border-glitch-border"
                    disabled={busy}
                    aria-label={t("manage.restore")}
                    onClick={() =>
                      void run(async () => {
                        const ver = await channelVersion(ch.id, ch.version);
                        await getCommunityClient().restoreChannel(
                          accessToken,
                          ch.id,
                          ver,
                        );
                      }, t("manage.done.channelRestored"))
                    }
                  >
                    <RotateCcw className="size-3.5" />
                  </Button>
                ) : (
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    className="border-glitch-border"
                    disabled={busy}
                    aria-label={t("manage.archive")}
                    onClick={() =>
                      void run(async () => {
                        const ver = await channelVersion(ch.id, ch.version);
                        await getCommunityClient().archiveChannel(
                          accessToken,
                          ch.id,
                          ver,
                        );
                      }, t("manage.done.channelArchived"))
                    }
                  >
                    <Archive className="size-3.5" />
                  </Button>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  disabled={busy}
                  aria-label={t("manage.delete")}
                  onClick={() =>
                    window.confirm(t("manage.deleteConfirm", { name: ch.name })) &&
                    void run(async () => {
                      const ver = await channelVersion(ch.id, ch.version);
                      await getCommunityClient().deleteChannel(
                        accessToken,
                        ch.id,
                        ver,
                      );
                    }, t("manage.done.channelDeleted"))
                  }
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            </DraggableChannelRow>
            );
          })}
        </Reorder.Group>
      </section>

      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {editing ? t("manage.editChannel") : t("manage.createChannel")}
            </DialogTitle>
          </DialogHeader>
          <div className="space-y-3">
            <label className="block text-xs font-medium text-glitch-muted" htmlFor="ch-name">{t("manage.name")}</label>
            <Input
              id="ch-name"
              value={draft.name}
              onChange={(e) => {
                const name = e.target.value;
                setDraft((d) => ({
                  ...d,
                  name,
                  slug: editing ? d.slug : slugFromName(name),
                }));
              }}
            />
            <label className="block text-xs font-medium text-glitch-muted" htmlFor="ch-slug">{t("manage.slug")}</label>
            <Input
              id="ch-slug"
              value={draft.slug}
              onChange={(e) =>
                setDraft((d) => ({ ...d, slug: e.target.value }))
              }
              placeholder="slug"
              className="font-mono text-sm"
            />
            <label className="block text-xs font-medium text-glitch-muted" htmlFor="ch-type">{t("manage.type")}</label>
            <select
              id="ch-type"
              className="h-9 w-full rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={draft.channelType}
              disabled={Boolean(editing)}
              onChange={(e) =>
                setDraft((d) => ({
                  ...d,
                  channelType: e.target.value as ChannelType,
                }))
              }
            >
              <option value="TEXT">{t("manage.types.TEXT")}</option>
              <option value="ANNOUNCEMENT">{t("manage.types.ANNOUNCEMENT")}</option>
              <option value="LIVE">{t("manage.types.LIVE")}</option>
              <option value="VOICE">{t("manage.types.VOICE")}</option>
            </select>
            {draft.channelType === "VOICE" ? (
              <>
                <label className="block text-xs font-medium text-glitch-muted" htmlFor="ch-user-limit">
                  {t("manage.userLimit")}
                </label>
                <Input
                  id="ch-user-limit"
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={25}
                  value={draft.userLimit ?? ""}
                  placeholder="25"
                  onChange={(e) => {
                    const raw = e.target.value.trim();
                    const n = Math.round(Number(raw));
                    setDraft((d) => ({
                      ...d,
                      userLimit: raw === "" || !Number.isFinite(n) ? null : Math.min(25, Math.max(1, n)),
                    }));
                  }}
                />
                <p className="text-xs text-glitch-muted">{t("manage.userLimitHint")}</p>
              </>
            ) : null}
            <label className="block text-xs font-medium text-glitch-muted" htmlFor="ch-visibility">{t("manage.visibility")}</label>
            <select
              id="ch-visibility"
              className="h-9 w-full rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={draft.visibility}
              onChange={(e) =>
                setDraft((d) => ({
                  ...d,
                  visibility: e.target.value as ChannelVisibility,
                }))
              }
            >
              <option value="INHERIT">{t("manage.visibilities.INHERIT")}</option>
              <option value="PUBLIC">{t("manage.visibilities.PUBLIC")}</option>
              <option value="PRIVATE">{t("manage.visibilities.PRIVATE")}</option>
            </select>
            <label className="block text-xs font-medium text-glitch-muted" htmlFor="ch-topic">{t("manage.topic")}</label>
            <Input
              id="ch-topic"
              value={draft.topic}
              onChange={(e) =>
                setDraft((d) => ({ ...d, topic: e.target.value }))
              }
            />
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setFormOpen(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              disabled={busy || !draft.name.trim()}
              onClick={() =>
                void run(async () => {
                  if (editing) {
                    const ver = await channelVersion(
                      editing.id,
                      editing.version,
                    );
                    await getCommunityClient().patchChannel(
                      accessToken,
                      editing.id,
                      {
                        name: draft.name,
                        slug: draft.slug,
                        topic: draft.topic || null,
                        visibility: draft.visibility,
                        nsfw: draft.nsfw,
                        slowmode_seconds: draft.slowmodeSeconds,
                        retention_days: draft.retentionDays,
                        ...(editing.channelType === "VOICE" ? { user_limit: draft.userLimit ?? null } : {}),
                      },
                      ver,
                    );
                  } else {
                    const created = await getCommunityClient().createChannel(
                      accessToken,
                      community.id,
                      {
                        name: draft.name,
                        slug: draft.slug || null,
                        channel_type: draft.channelType,
                        category_id: draft.categoryId,
                        visibility: draft.visibility,
                        topic: draft.topic || null,
                        nsfw: draft.nsfw,
                        slowmode_seconds: draft.slowmodeSeconds,
                        ...(draft.channelType === "VOICE" && draft.userLimit ? { user_limit: draft.userLimit } : {}),
                      },
                    );
                    channelDetailToNode(created);
                  }
                  setFormOpen(false);
                }, editing ? t("manage.done.channelUpdated") : t("manage.done.channelCreated"))
              }
            >
              {t("common.save")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

/** One channel row; only the grip starts a drag, so buttons and selects keep working. */
function DraggableChannelRow({
  value,
  disabled,
  label,
  onDrop,
  onStep,
  children,
}: {
  value: string;
  disabled: boolean;
  label: string;
  onDrop: () => void;
  onStep: (dir: -1 | 1) => void;
  children: React.ReactNode;
}) {
  const controls = useDragControls();
  const reduce = useReducedMotion();
  return (
    <Reorder.Item
      as="li"
      value={value}
      dragListener={false}
      dragControls={controls}
      onDragEnd={onDrop}
      layout={reduce ? undefined : "position"}
      whileDrag={{ scale: 1.01, boxShadow: "0 14px 36px rgb(0 0 0 / 0.4)", zIndex: 20 }}
      className="relative flex flex-wrap items-center gap-2 rounded-xl border border-glitch-border/70 bg-glitch-bg px-2 py-2.5"
    >
      <button
        type="button"
        aria-label={label}
        title={label}
        disabled={disabled}
        onPointerDown={(e) => {
          if (disabled) return;
          e.preventDefault();
          controls.start(e);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowUp" || e.key === "ArrowDown") {
            e.preventDefault();
            onStep(e.key === "ArrowUp" ? -1 : 1);
          }
        }}
        className="grid h-9 w-6 shrink-0 cursor-grab touch-none place-items-center rounded-md text-glitch-muted outline-none hover:bg-glitch-surface hover:text-glitch-text focus-visible:ring-2 focus-visible:ring-glitch-accent active:cursor-grabbing disabled:cursor-not-allowed disabled:opacity-40"
      >
        <GripVertical className="size-4" />
      </button>
      {children}
    </Reorder.Item>
  );
}
