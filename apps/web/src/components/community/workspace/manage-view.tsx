"use client";

import { useState } from "react";
import Link from "next/link";
import {
  Archive,
  ArrowDown,
  ArrowUp,
  Plus,
  RotateCcw,
  Trash2,
} from "lucide-react";

import { StatusBadge } from "@/components/community/status-badge";
import { CommunityChannelQuotaHint } from "@/components/subscription/entitlement-hint";
import { LiveManageView } from "@/components/community/workspace/live-manage-view";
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
import { isCommunityLive } from "@/lib/community/community-data-source";
import { canManageChannels, channelTypeLabel } from "@/lib/community/permissions";
import { slugFromName } from "@/lib/community/slug";
import { cn } from "@/lib/utils";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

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

export function ManageView({ community }: { community: CommunityWorld }) {
  if (isCommunityLive()) {
    return <LiveManageView community={community} />;
  }
  return <FixtureManageView community={community} />;
}

function FixtureManageView({ community }: { community: CommunityWorld }) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensureBundle = useCommunityWorkspaceStore((s) => s.ensureBundle);
  const createCategory = useCommunityWorkspaceStore((s) => s.createCategory);
  const renameCategory = useCommunityWorkspaceStore((s) => s.renameCategory);
  const archiveCategory = useCommunityWorkspaceStore((s) => s.archiveCategory);
  const createChannel = useCommunityWorkspaceStore((s) => s.createChannel);
  const updateChannel = useCommunityWorkspaceStore((s) => s.updateChannel);
  const moveChannelStep = useCommunityWorkspaceStore((s) => s.moveChannelStep);
  const setChannelCategory = useCommunityWorkspaceStore((s) => s.setChannelCategory);
  const archiveChannel = useCommunityWorkspaceStore((s) => s.archiveChannel);
  const restoreChannel = useCommunityWorkspaceStore((s) => s.restoreChannel);
  const softDeleteChannel = useCommunityWorkspaceStore((s) => s.softDeleteChannel);
  const conflictNotice = useCommunityWorkspaceStore((s) => s.conflictNotice);

  const bundle = ensureBundle(community.id);
  const [catName, setCatName] = useState("");
  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<ChannelNode | null>(null);
  const [draft, setDraft] = useState<ChannelFormDraft>(emptyDraft(null));

  if (!canManageChannels(persona)) {
    return (
      <div className="mx-auto flex min-h-[50vh] max-w-md flex-col items-center justify-center px-4 text-center">
        <h1 className="font-display text-xl font-semibold text-glitch-text">
          Manage channels
        </h1>
        <p className="mt-2 text-sm text-glitch-muted">
          Requires MANAGE_CHANNELS
          {isCommunityLive()
            ? "."
            : ". Switch the preview persona to Owner or Moderator."}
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

  const activeCategories = bundle.categories.filter((c) => !c.archived);
  const channels = [...bundle.channels]
    .filter((c) => c.state !== "DELETED")
    .sort((a, b) => a.position - b.position);

  function openCreate(categoryId: string | null) {
    setEditing(null);
    setDraft(emptyDraft(categoryId));
    setFormOpen(true);
  }

  function openEdit(ch: ChannelNode) {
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
  }

  function submitForm() {
    if (editing) {
      updateChannel(community.id, editing.id, draft);
    } else {
      createChannel(community.id, draft);
    }
    setFormOpen(false);
  }

  return (
    <div className="mx-auto max-w-3xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-2xl font-semibold text-glitch-text">
        Channel management
      </h1>
      <p className="mt-1 text-sm text-glitch-muted">
        Local preview mutations only — before_id / after_id via Up/Down. No
        editable raw position fields.
      </p>
      {conflictNotice ? (
        <p className="mt-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-sm text-amber-200">
          {conflictNotice}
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
            onClick={() => {
              createCategory(community.id, catName);
              setCatName("");
            }}
          >
            <Plus className="size-4" />
            Add
          </Button>
        </div>
        <ul className="mt-4 space-y-2">
          {activeCategories.map((cat) => (
            <li
              key={cat.id}
              className="flex flex-wrap items-center gap-2 rounded-lg border border-glitch-border/70 px-3 py-2"
            >
              <Input
                className="h-8 max-w-xs"
                defaultValue={cat.name}
                onBlur={(e) => {
                  if (e.target.value.trim() !== cat.name) {
                    renameCategory(community.id, cat.id, e.target.value);
                  }
                }}
                aria-label={`Rename ${cat.name}`}
              />
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="border-glitch-border"
                onClick={() => openCreate(cat.id)}
              >
                Add channel
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => archiveCategory(community.id, cat.id)}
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
          <Button type="button" size="sm" onClick={() => openCreate(null)}>
            <Plus className="size-4" />
            Create channel
          </Button>
        </div>
        <div className="mb-3">
          <CommunityChannelQuotaHint
            communityId={community.id}
            communitySlug={community.slug}
          />
        </div>
        <ul className="space-y-2">
          {channels.map((ch) => (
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
                  <span className="text-[10px] text-glitch-muted">v{ch.version}</span>
                </div>
                <p className="truncate text-xs text-glitch-muted">
                  {ch.topic || "No topic"} · category{" "}
                  {activeCategories.find((c) => c.id === ch.categoryId)?.name ??
                    "—"}
                </p>
              </div>
              <div className="flex flex-wrap gap-1">
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  aria-label="Move up"
                  onClick={() => moveChannelStep(community.id, ch.id, "up")}
                >
                  <ArrowUp className="size-3.5" />
                </Button>
                <Button
                  type="button"
                  variant="outline"
                  size="icon-sm"
                  className="border-glitch-border"
                  aria-label="Move down"
                  onClick={() => moveChannelStep(community.id, ch.id, "down")}
                >
                  <ArrowDown className="size-3.5" />
                </Button>
                <select
                  className="h-7 rounded-md border border-glitch-border bg-glitch-bg px-1 text-xs text-glitch-text"
                  value={ch.categoryId ?? ""}
                  aria-label="Move to category"
                  onChange={(e) =>
                    setChannelCategory(
                      community.id,
                      ch.id,
                      e.target.value || null,
                    )
                  }
                >
                  <option value="">Uncategorized</option>
                  {activeCategories.map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
                </select>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => openEdit(ch)}
                >
                  Edit
                </Button>
                {ch.state === "ARCHIVED" ? (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Restore"
                    onClick={() => restoreChannel(community.id, ch.id)}
                  >
                    <RotateCcw className="size-3.5" />
                  </Button>
                ) : (
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label="Archive"
                    onClick={() => archiveChannel(community.id, ch.id)}
                  >
                    <Archive className="size-3.5" />
                  </Button>
                )}
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label="Soft delete"
                  onClick={() => softDeleteChannel(community.id, ch.id)}
                >
                  <Trash2 className="size-3.5" />
                </Button>
              </div>
            </li>
          ))}
        </ul>
      </section>

      <Dialog open={formOpen} onOpenChange={setFormOpen}>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {editing ? "Edit channel" : "Create channel"}
            </DialogTitle>
          </DialogHeader>
          <div className="grid gap-3">
            <label className="grid gap-1 text-xs text-glitch-muted">
              Name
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
              />
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Slug
              <Input
                value={draft.slug}
                onChange={(e) =>
                  setDraft((d) => ({ ...d, slug: e.target.value }))
                }
              />
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Type
              <select
                className="h-8 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
                value={draft.channelType}
                onChange={(e) =>
                  setDraft((d) => ({
                    ...d,
                    channelType: e.target.value as ChannelType,
                  }))
                }
              >
                <option value="TEXT">Text — conversation</option>
                <option value="ANNOUNCEMENT">Announcement — publish restricted</option>
                <option value="LIVE">Live — future shell</option>
              </select>
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Category
              <select
                className="h-8 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
                value={draft.categoryId ?? ""}
                onChange={(e) =>
                  setDraft((d) => ({
                    ...d,
                    categoryId: e.target.value || null,
                  }))
                }
              >
                <option value="">Uncategorized</option>
                {activeCategories.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Topic
              <Input
                value={draft.topic}
                onChange={(e) =>
                  setDraft((d) => ({ ...d, topic: e.target.value }))
                }
              />
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Visibility
              <select
                className="h-8 rounded-lg border border-glitch-border bg-glitch-bg px-2 text-sm text-glitch-text"
                value={draft.visibility}
                onChange={(e) =>
                  setDraft((d) => ({
                    ...d,
                    visibility: e.target.value as ChannelVisibility,
                  }))
                }
              >
                <option value="INHERIT">Inherit (community base)</option>
                <option value="PUBLIC">Public</option>
                <option value="PRIVATE">Private</option>
              </select>
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Slowmode (seconds)
              <Input
                type="number"
                min={0}
                value={draft.slowmodeSeconds}
                onChange={(e) =>
                  setDraft((d) => ({
                    ...d,
                    slowmodeSeconds: Number(e.target.value) || 0,
                  }))
                }
              />
            </label>
            <label className="flex items-center gap-2 text-xs text-glitch-muted">
              <input
                type="checkbox"
                checked={draft.nsfw}
                onChange={(e) =>
                  setDraft((d) => ({ ...d, nsfw: e.target.checked }))
                }
              />
              NSFW
            </label>
            <label className="grid gap-1 text-xs text-glitch-muted">
              Retention days (optional)
              <Input
                type="number"
                min={0}
                value={draft.retentionDays ?? ""}
                onChange={(e) =>
                  setDraft((d) => ({
                    ...d,
                    retentionDays: e.target.value
                      ? Number(e.target.value)
                      : null,
                  }))
                }
              />
            </label>
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => setFormOpen(false)}>
              Cancel
            </Button>
            <Button type="button" onClick={submitForm}>
              {editing ? "Save" : "Create"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
