"use client";

import { useMemo, useState } from "react";
import Link from "next/link";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Archive,
  ArrowDown,
  ArrowUp,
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
import { channelTypeLabel } from "@/lib/community/permissions";
import { communityQueryKeys } from "@/lib/community/query-keys";
import { slugFromName } from "@/lib/community/slug";
import { cn } from "@/lib/utils";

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
      if (!accessToken) throw new Error("Sign in required");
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

  async function invalidate() {
    void queryClient.invalidateQueries({
      queryKey: workspaceHydrateQueryKey(community.slug),
    });
    void queryClient.invalidateQueries({
      queryKey: communityQueryKeys.workspace(community.id),
    });
    await treeQ.refetch();
  }

  async function run(fn: () => Promise<void>, ok: string) {
    if (!accessToken) return;
    setBusy(true);
    setNotice(null);
    try {
      await fn();
      setNotice(ok);
      await invalidate();
    } catch (err) {
      const e = err instanceof IdentityApiError ? err : null;
      setNotice(e?.message ?? "Action failed.");
    } finally {
      setBusy(false);
    }
  }

  async function channelVersion(channelId: string, fallback: number) {
    if (!accessToken) return fallback;
    if (fallback > 0) return fallback;
    const detail = await getCommunityClient().getChannel(
      accessToken,
      channelId,
    );
    return detail.version;
  }

  if (!accessToken) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center text-sm text-glitch-muted">
        Sign in to manage channels.
      </div>
    );
  }
  if (!allowed) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Manage channels
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          Requires MANAGE_CHANNELS from #15.
        </p>
        <Link
          href={`/app/communities/${community.slug}/overview`}
          className={cn(buttonVariants({ variant: "link" }), "mt-4 text-glitch-accent")}
        >
          Back to overview
        </Link>
      </div>
    );
  }

  if (treeQ.isLoading) {
    return (
      <div className="flex min-h-[40vh] items-center justify-center text-sm text-glitch-muted">
        Loading channels…
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Channel management
      </h1>
      <p className="mt-1 text-sm text-glitch-muted">
        Live #34–42 via Community Service. Category rename uses tree #33
        version.
      </p>
      {notice ? (
        <p className="mt-3 rounded-lg border border-glitch-border/70 px-3 py-2 text-xs text-glitch-muted">
          {notice}
        </p>
      ) : null}

      <section className="mt-8">
        <h2 className="font-display text-lg font-semibold text-glitch-text">
          Categories
        </h2>
        <div className="mt-3 flex gap-2">
          <Input
            value={catName}
            onChange={(e) => setCatName(e.target.value)}
            placeholder="New category name"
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
              }, "Category created.")
            }
          >
            <Plus className="size-4" />
            Add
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
                    setNotice(
                      "Category version missing from tree — refresh and retry.",
                    );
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
                  }, "Category renamed.");
                }}
                aria-label={`Rename ${cat.name}`}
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
                Add channel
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
                    "Category archived.",
                  )
                }
              >
                Archive
              </Button>
            </li>
          ))}
        </ul>
      </section>

      <section className="mt-10">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h2 className="font-display text-lg font-semibold text-glitch-text">
            Channels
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
            Create channel
          </Button>
        </div>
        <ul className="space-y-2">
          {sortedChannels.map((ch, idx) => (
            <li
              key={ch.id}
              className="flex flex-wrap items-center gap-2 rounded-xl border border-glitch-border/70 px-3 py-2.5"
            >
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-medium text-glitch-text">#{ch.name}</span>
                  <StatusBadge>{channelTypeLabel(ch.channelType)}</StatusBadge>
                  <StatusBadge>{ch.visibility}</StatusBadge>
                  {ch.state === "ARCHIVED" ? (
                    <StatusBadge tone="warn">Archived</StatusBadge>
                  ) : null}
                </div>
                <p className="truncate text-xs text-glitch-muted">
                  {ch.topic || "No topic"}
                </p>
              </div>
              <div className="flex flex-wrap gap-1">
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  disabled={busy || idx === 0}
                  aria-label="Move up"
                  onClick={() =>
                    void run(async () => {
                      const ver = await channelVersion(ch.id, ch.version);
                      const before = sortedChannels[idx - 1];
                      await getCommunityClient().moveChannel(
                        accessToken,
                        ch.id,
                        {
                          category_id: ch.categoryId,
                          before_id: before?.id ?? null,
                          after_id: null,
                        },
                        ver,
                      );
                    }, "Channel moved.")
                  }
                >
                  <ArrowUp className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  disabled={busy || idx >= sortedChannels.length - 1}
                  aria-label="Move down"
                  onClick={() =>
                    void run(async () => {
                      const ver = await channelVersion(ch.id, ch.version);
                      const after = sortedChannels[idx + 1];
                      await getCommunityClient().moveChannel(
                        accessToken,
                        ch.id,
                        {
                          category_id: ch.categoryId,
                          before_id: null,
                          after_id: after?.id ?? null,
                        },
                        ver,
                      );
                    }, "Channel moved.")
                  }
                >
                  <ArrowDown className="size-3.5" />
                </Button>
                <select
                  className="h-7 rounded-md border border-glitch-border bg-glitch-bg px-1 text-xs text-glitch-text"
                  value={ch.categoryId ?? ""}
                  aria-label="Move to category"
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
                    }, "Category updated.");
                  }}
                >
                  <option value="">Uncategorized</option>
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
                    });
                    setFormOpen(true);
                  }}
                >
                  Edit
                </Button>
                {ch.state === "ARCHIVED" ? (
                  <Button
                    type="button"
                    variant="outline"
                    size="icon-sm"
                    className="border-glitch-border"
                    disabled={busy}
                    aria-label="Restore"
                    onClick={() =>
                      void run(async () => {
                        const ver = await channelVersion(ch.id, ch.version);
                        await getCommunityClient().restoreChannel(
                          accessToken,
                          ch.id,
                          ver,
                        );
                      }, "Channel restored.")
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
                    aria-label="Archive"
                    onClick={() =>
                      void run(async () => {
                        const ver = await channelVersion(ch.id, ch.version);
                        await getCommunityClient().archiveChannel(
                          accessToken,
                          ch.id,
                          ver,
                        );
                      }, "Channel archived.")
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
                  aria-label="Delete"
                  onClick={() =>
                    void run(async () => {
                      const ver = await channelVersion(ch.id, ch.version);
                      await getCommunityClient().deleteChannel(
                        accessToken,
                        ch.id,
                        ver,
                      );
                    }, "Channel deleted.")
                  }
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            </li>
          ))}
        </ul>
      </section>

      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {editing ? "Edit channel" : "Create channel"}
            </DialogTitle>
          </DialogHeader>
          <div className="space-y-3">
            <Input
              value={draft.name}
              onChange={(e) => {
                const name = e.target.value;
                setDraft((d) => ({
                  ...d,
                  name,
                  slug: editing ? d.slug : slugFromName(name),
                }));
              }}
              placeholder="Name"
            />
            <Input
              value={draft.slug}
              onChange={(e) =>
                setDraft((d) => ({ ...d, slug: e.target.value }))
              }
              placeholder="slug"
              className="font-mono text-sm"
            />
            <select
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
              <option value="TEXT">TEXT</option>
              <option value="ANNOUNCEMENT">ANNOUNCEMENT</option>
              <option value="LIVE">LIVE</option>
            </select>
            <select
              className="h-9 w-full rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm"
              value={draft.visibility}
              onChange={(e) =>
                setDraft((d) => ({
                  ...d,
                  visibility: e.target.value as ChannelVisibility,
                }))
              }
            >
              <option value="INHERIT">INHERIT</option>
              <option value="PUBLIC">PUBLIC</option>
              <option value="PRIVATE">PRIVATE</option>
            </select>
            <Input
              value={draft.topic}
              onChange={(e) =>
                setDraft((d) => ({ ...d, topic: e.target.value }))
              }
              placeholder="Topic"
            />
          </div>
          <DialogFooter>
            <Button
              type="button"
              variant="ghost"
              onClick={() => setFormOpen(false)}
            >
              Cancel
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
                      },
                    );
                    channelDetailToNode(created);
                  }
                  setFormOpen(false);
                }, editing ? "Channel updated." : "Channel created.")
              }
            >
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
