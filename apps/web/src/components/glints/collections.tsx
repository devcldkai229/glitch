"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Check, Flag, Layers, Loader2, LogOut, Plus, Trash2, UserPlus, X } from "lucide-react";
import { toast } from "sonner";

import { CardsSkeleton, EmptyState, ErrorState } from "@/components/common/states";
import { UserAvatar } from "@/components/common/user-avatar";
import { CommentsSheet } from "@/components/glints/comments-sheet";
import { GlintCard } from "@/components/glints/glint-card";
import { Button, buttonVariants } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useShell } from "@/hooks/bff/use-shell";
import { useCollection, useCollectionAction, useCreateCollection, useGlintList, useMyCollections, useUserCollections } from "@/hooks/glints/use-glints";
import { useT } from "@/i18n/provider";
import { bffFetch, BffError } from "@/lib/bff/client";
import type { Collection, CollectionKind, CollectionVisibility, Glint, GlintRefs } from "@/lib/glints/types";
import { cn } from "@/lib/utils";

const SELECT =
  "h-9 w-full rounded-lg border border-glitch-border bg-glitch-surface px-2.5 text-sm text-glitch-text outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent";

function CollectionTile({ c, owner }: { c: Collection; owner?: string }) {
  const t = useT();
  return (
    <Link
      href={`/app/glints/collections/${c.id}`}
      className="flex items-start gap-3 rounded-xl border border-glitch-border bg-glitch-surface p-4 outline-none transition hover:border-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent"
    >
      {c.kind === "TRAIL" ? <Flag className="mt-0.5 size-5 text-glitch-accent" aria-hidden /> : <Layers className="mt-0.5 size-5 text-glitch-accent" aria-hidden />}
      <span className="min-w-0 flex-1">
        <span className="block truncate font-medium text-glitch-text">{c.title}</span>
        <span className="line-clamp-2 text-xs text-glitch-muted">{c.description || t(c.kind === "TRAIL" ? "glints.collections.trailHint" : "glints.collections.collabHint")}</span>
        <span className="mt-1 block text-[11px] text-glitch-muted">
          {t(`glints.collections.${c.kind}`)} · {t(`glints.collections.vis.${c.visibility}`)}
          {owner ? ` · ${t("glints.collections.by", { name: owner })}` : ""}
        </span>
      </span>
    </Link>
  );
}

export function CreateCollectionButton() {
  const t = useT();
  const create = useCreateCollection();
  const [open, setOpen] = useState(false);
  const [kind, setKind] = useState<CollectionKind>("TRAIL");
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [visibility, setVisibility] = useState<CollectionVisibility>("PUBLIC");
  const ok = title.trim().length > 0 && title.length <= 120 && description.length <= 1000;
  return (
    <>
      <Button size="sm" onClick={() => setOpen(true)}>
        <Plus aria-hidden /> {t("glints.collections.create")}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("glints.collections.create")}</DialogTitle>
            <DialogDescription>{t(kind === "TRAIL" ? "glints.collections.trailHint" : "glints.collections.collabHint")}</DialogDescription>
          </DialogHeader>
          <div role="radiogroup" aria-label={t("glints.collections.kind")} className="grid grid-cols-2 gap-2">
            {(["TRAIL", "COLLAB"] as const).map((k) => (
              <button
                key={k}
                type="button"
                role="radio"
                aria-checked={kind === k}
                onClick={() => setKind(k)}
                className={cn(
                  "rounded-lg border px-3 py-2 text-sm outline-none focus-visible:ring-2 focus-visible:ring-glitch-accent",
                  kind === k ? "border-glitch-accent bg-glitch-accent/10 text-glitch-text" : "border-glitch-border text-glitch-muted",
                )}
              >
                {t(`glints.collections.${k}`)}
              </button>
            ))}
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="col-title">{t("glints.collections.name")}</Label>
            <Input id="col-title" value={title} maxLength={120} onChange={(e) => setTitle(e.target.value)} />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="col-desc">{t("glints.collections.description")}</Label>
            <Textarea id="col-desc" value={description} maxLength={1000} rows={3} onChange={(e) => setDescription(e.target.value)} />
          </div>
          <div className="space-y-1.5">
            <Label htmlFor="col-vis">{t("glints.collections.visibility")}</Label>
            <select id="col-vis" className={SELECT} value={visibility} onChange={(e) => setVisibility(e.target.value as CollectionVisibility)}>
              {(["PUBLIC", "FOLLOWERS", "ONLY_ME"] as const).map((v) => (
                <option key={v} value={v}>
                  {t(`glints.collections.vis.${v}`)}
                </option>
              ))}
            </select>
          </div>
          <DialogFooter>
            <Button
              disabled={!ok || create.isPending}
              onClick={() =>
                create.mutate(
                  { kind, title: title.trim(), description, visibility },
                  {
                    onSuccess: () => {
                      toast.success(t("glints.collections.created"));
                      setOpen(false);
                      setTitle("");
                      setDescription("");
                    },
                    onError: () => toast.error(t("glints.collections.error")),
                  },
                )
              }
            >
              {create.isPending ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : null}
              {t("glints.collections.create")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

/** /app/glints/collections: yours, the Collabs you contribute to, and invitations. */
export function CollectionsHome() {
  const t = useT();
  const q = useMyCollections();
  const act = useCollectionAction();
  const name = (id: string) => q.data?.profiles?.[id]?.displayName;
  const respond = (id: string, accept: boolean) =>
    act.mutate({ method: "POST", path: `/${id}/invitation`, body: { accept } }, { onError: () => toast.error(t("glints.collections.error")) });
  const sections: Array<{ key: "owned" | "joined"; title: string }> = [
    { key: "owned", title: t("glints.collections.owned") },
    { key: "joined", title: t("glints.collections.joined") },
  ];
  return (
    <div className="mx-auto w-full max-w-3xl space-y-6 px-4 py-6">
      <header className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="font-display text-2xl font-semibold text-glitch-text">{t("glints.collections.title")}</h1>
          <p className="text-sm text-glitch-muted">{t("glints.collections.subtitle")}</p>
        </div>
        <CreateCollectionButton />
      </header>
      {q.isLoading ? (
        <CardsSkeleton count={2} />
      ) : q.isError ? (
        <ErrorState onRetry={() => void q.refetch()} />
      ) : (
        <>
          {q.data?.invites?.length ? (
            <section aria-labelledby="col-invites" className="space-y-2">
              <h2 id="col-invites" className="font-display text-lg font-semibold text-glitch-text">
                {t("glints.collections.invites")}
              </h2>
              <ul className="space-y-2">
                {q.data.invites.map((c) => (
                  <li key={c.id} className="flex flex-wrap items-center gap-2 rounded-xl border border-glitch-accent/40 p-3">
                    <span className="min-w-0 flex-1 text-sm text-glitch-text">
                      <span className="block font-medium">{c.title}</span>
                      <span className="text-xs text-glitch-muted">{t("glints.collections.invitedYou", { name: name(c.owner_user_id) ?? "…" })}</span>
                    </span>
                    <Button size="sm" onClick={() => respond(c.id, true)} disabled={act.isPending}>
                      <Check aria-hidden /> {t("glints.collections.accept")}
                    </Button>
                    <Button size="sm" variant="outline" onClick={() => respond(c.id, false)} disabled={act.isPending}>
                      <X aria-hidden /> {t("glints.collections.decline")}
                    </Button>
                  </li>
                ))}
              </ul>
            </section>
          ) : null}
          {sections.map((s) =>
            q.data?.[s.key]?.length ? (
              <section key={s.key} aria-labelledby={`col-${s.key}`} className="space-y-2">
                <h2 id={`col-${s.key}`} className="font-display text-lg font-semibold text-glitch-text">
                  {s.title}
                </h2>
                <ul className="grid gap-2 sm:grid-cols-2">
                  {q.data[s.key]!.map((c) => (
                    <li key={c.id}>
                      <CollectionTile c={c} owner={s.key === "joined" ? name(c.owner_user_id) : undefined} />
                    </li>
                  ))}
                </ul>
              </section>
            ) : null,
          )}
          {!q.data?.owned?.length && !q.data?.joined?.length && !q.data?.invites?.length ? (
            <EmptyState icon={Layers} title={t("glints.collections.empty")} description={t("glints.collections.emptyBody")} action={<CreateCollectionButton />} />
          ) : null}
        </>
      )}
    </div>
  );
}

/** Collections on someone's profile (only those Publishing lets the viewer see). */
export function UserCollections({ userId }: { userId: string }) {
  const t = useT();
  const q = useUserCollections(userId);
  if (!q.data?.items?.length) return null;
  return (
    <section aria-labelledby="profile-collections" className="space-y-3">
      <h2 id="profile-collections" className="font-display text-lg font-semibold text-glitch-text">
        {t("glints.collections.title")}
      </h2>
      <ul className="grid gap-2 sm:grid-cols-2">
        {q.data.items.map((c) => (
          <li key={c.id}>
            <CollectionTile c={c} />
          </li>
        ))}
      </ul>
    </section>
  );
}

function AddOwnGlint({ collectionId, trail }: { collectionId: string; trail: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const q = useGlintList(open ? "me/glints" : null, { limit: 30 });
  const act = useCollectionAction();
  const [milestone, setMilestone] = useState("");
  const mine = (q.data?.pages ?? []).flatMap((p) => p.items).filter((g) => g.state === "PUBLISHED");
  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        <Plus aria-hidden /> {t("glints.collections.addGlint")}
      </Button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="max-h-[85svh] overflow-y-auto sm:max-w-md">
          <DialogHeader>
            <DialogTitle>{t("glints.collections.addGlint")}</DialogTitle>
            <DialogDescription>{t("glints.collections.pickGlint")}</DialogDescription>
          </DialogHeader>
          {trail ? (
            <div className="space-y-1.5">
              <Label htmlFor="col-milestone">{t("glints.collections.milestone")}</Label>
              <Input
                id="col-milestone"
                value={milestone}
                maxLength={80}
                placeholder={t("glints.collections.milestonePlaceholder")}
                onChange={(e) => setMilestone(e.target.value)}
              />
            </div>
          ) : null}
          {q.isLoading ? (
            <p className="text-sm text-glitch-muted">…</p>
          ) : mine.length === 0 ? (
            <p className="text-sm text-glitch-muted">{t("glints.collections.noOwnGlints")}</p>
          ) : (
            <ul className="space-y-1.5">
              {mine.map((g) => (
                <li key={g.id}>
                  <button
                    type="button"
                    disabled={act.isPending}
                    onClick={() =>
                      act.mutate(
                        { method: "POST", path: `/${collectionId}/items`, body: { glint_id: g.id, milestone: trail && milestone.trim() ? milestone.trim() : undefined } },
                        {
                          onSuccess: () => {
                            toast.success(t("glints.collections.added"));
                            setOpen(false);
                            setMilestone("");
                          },
                          onError: (err) =>
                            toast.error(err instanceof BffError && err.code === "limit_reached" ? t("glints.card.limit") : t("glints.collections.addFailed")),
                        },
                      )
                    }
                    className="w-full rounded-lg border border-glitch-border px-3 py-2 text-left text-sm text-glitch-text outline-none hover:border-glitch-accent/60 focus-visible:ring-2 focus-visible:ring-glitch-accent"
                  >
                    <span className="line-clamp-2">{g.title || g.caption || t(`glints.format.${g.format}`)}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </DialogContent>
      </Dialog>
    </>
  );
}

function InviteForm({ collectionId }: { collectionId: string }) {
  const t = useT();
  const act = useCollectionAction();
  const [handle, setHandle] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    const h = handle.trim().replace(/^@/, "");
    if (!h) return;
    setBusy(true);
    try {
      const p = await bffFetch<{ id: string }>(`/api/profile/${encodeURIComponent(h)}`);
      await act.mutateAsync({ method: "POST", path: `/${collectionId}/contributors`, body: { user_id: p.id } });
      toast.success(t("glints.collections.invited"));
      setHandle("");
    } catch {
      toast.error(t("glints.collections.inviteFailed"));
    } finally {
      setBusy(false);
    }
  };
  return (
    <form
      className="flex items-end gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <div className="min-w-0 flex-1 space-y-1">
        <Label htmlFor="col-invite">{t("glints.collections.inviteLabel")}</Label>
        <Input id="col-invite" value={handle} placeholder="@handle" onChange={(e) => setHandle(e.target.value)} />
      </div>
      <Button type="submit" size="sm" disabled={busy || !handle.trim()}>
        {busy ? <Loader2 className="motion-safe:animate-spin" aria-hidden /> : <UserPlus aria-hidden />} {t("glints.collections.invite")}
      </Button>
    </form>
  );
}

/** /app/glints/collections/{id}: a Collab or a Trail as the viewer may see it. */
export function CollectionPage({ id }: { id: string }) {
  const t = useT();
  const q = useCollection(id);
  const act = useCollectionAction();
  const meId = useShell().data?.me?.id;
  const router = useRouter();
  const [comments, setComments] = useState<Glint | null>(null);
  if (q.isLoading) {
    return (
      <div className="mx-auto w-full max-w-2xl px-4 py-6">
        <CardsSkeleton count={2} />
      </div>
    );
  }
  if (q.isError || !q.data) {
    return (
      <div className="mx-auto w-full max-w-2xl px-4 py-6">
        {q.error instanceof BffError && q.error.status === 404 ? (
          <EmptyState icon={Layers} title={t("glints.collections.notFound")} description={t("glints.notFoundBody")} />
        ) : (
          <ErrorState onRetry={() => void q.refetch()} />
        )}
      </div>
    );
  }
  const c = q.data;
  const refs: GlintRefs = { profiles: c.profiles, communities: c.communities, channels: c.channels };
  const owner = c.role === "OWNER";
  const canAdd = owner || (c.role === "CONTRIBUTOR" && c.kind === "COLLAB");
  const run = (a: Parameters<typeof act.mutate>[0], ok?: string) =>
    act.mutate(a, { onSuccess: () => ok && toast.success(ok), onError: () => toast.error(t("glints.collections.error")) });
  const ownerName = c.profiles[c.owner_user_id]?.displayName ?? "…";
  return (
    <div className="mx-auto w-full max-w-2xl space-y-6 px-4 py-6">
      <header className="space-y-2">
        <p className="text-xs text-glitch-muted">
          {t(`glints.collections.${c.kind}`)} · {t(`glints.collections.vis.${c.visibility}`)} · {t("glints.collections.by", { name: ownerName })}
        </p>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">{c.title}</h1>
        {c.description ? <p className="whitespace-pre-wrap text-sm text-glitch-muted">{c.description}</p> : null}
        <div className="flex flex-wrap gap-2 pt-1">
          {canAdd ? <AddOwnGlint collectionId={c.id} trail={c.kind === "TRAIL"} /> : null}
          {c.role === "INVITED" ? (
            <>
              <Button size="sm" onClick={() => run({ method: "POST", path: `/${c.id}/invitation`, body: { accept: true } })}>
                <Check aria-hidden /> {t("glints.collections.accept")}
              </Button>
              <Button size="sm" variant="outline" onClick={() => run({ method: "POST", path: `/${c.id}/invitation`, body: { accept: false } })}>
                <X aria-hidden /> {t("glints.collections.decline")}
              </Button>
            </>
          ) : null}
          {c.role === "CONTRIBUTOR" ? (
            <Button size="sm" variant="outline" onClick={() => run({ method: "DELETE", path: `/${c.id}/contributors/me` }, t("glints.collections.left"))}>
              <LogOut aria-hidden /> {t("glints.collections.leave")}
            </Button>
          ) : null}
          {owner ? (
            <Button
              size="sm"
              variant="ghost"
              className="text-glitch-danger"
              onClick={() =>
                act.mutate(
                  { method: "DELETE", path: `/${c.id}` },
                  {
                    onSuccess: () => {
                      toast.success(t("glints.collections.deleted"));
                      router.push("/app/glints/collections");
                    },
                    onError: () => toast.error(t("glints.collections.error")),
                  },
                )
              }
            >
              <Trash2 aria-hidden /> {t("glints.collections.delete")}
            </Button>
          ) : null}
        </div>
      </header>

      {c.kind === "COLLAB" ? (
        <section aria-labelledby="col-people" className="space-y-2">
          <h2 id="col-people" className="text-sm font-semibold text-glitch-text">
            {t("glints.collections.contributors")}
          </h2>
          <ul className="flex flex-wrap gap-2">
            {[{ user_id: c.owner_user_id, state: "ACTIVE" as const }, ...c.contributors].map((p) => {
              const prof = c.profiles[p.user_id];
              return (
                <li key={p.user_id} className="flex items-center gap-1.5 rounded-full border border-glitch-border py-1 pr-2 pl-1 text-xs text-glitch-text">
                  <UserAvatar name={prof?.displayName ?? "?"} dicebearSeed={prof?.avatarSeed ?? null} size="sm" />
                  {prof ? <Link href={`/app/u/${prof.handle}`}>{prof.displayName}</Link> : "…"}
                  {p.state === "INVITED" ? <span className="text-glitch-muted">({t("glints.collections.invites")})</span> : null}
                  {owner && p.user_id !== c.owner_user_id && (p.state === "ACTIVE" || p.state === "INVITED") ? (
                    <button
                      type="button"
                      aria-label={t("glints.collections.removeItem")}
                      className="text-glitch-muted hover:text-glitch-danger"
                      onClick={() => run({ method: "DELETE", path: `/${c.id}/contributors/${p.user_id}` })}
                    >
                      <X className="size-3" aria-hidden />
                    </button>
                  ) : null}
                </li>
              );
            })}
          </ul>
          {owner ? <InviteForm collectionId={c.id} /> : null}
        </section>
      ) : null}

      {c.items.length === 0 ? (
        <EmptyState icon={Layers} title={t("glints.collections.noItems")} description={t("glints.collections.noItemsBody")} />
      ) : (
        <ol className={cn("space-y-5", c.kind === "TRAIL" && "relative border-l border-glitch-border pl-5")}>
          {c.items.map((it) => (
            <li key={it.glint.id} className="relative space-y-2">
              {c.kind === "TRAIL" ? <span aria-hidden className="absolute top-2 -left-[27px] size-3 rounded-full bg-glitch-accent ring-4 ring-glitch-bg" /> : null}
              {it.milestone ? <p className="font-display text-sm font-semibold text-glitch-accent">{it.milestone}</p> : null}
              {it.state === "PENDING" ? <p className="text-xs text-glitch-muted">{t("glints.collections.pending")}</p> : null}
              <GlintCard g={it.glint} refs={refs} onComments={setComments} />
              {owner || it.added_by === meId ? (
                <div className="flex flex-wrap gap-2">
                  {owner && it.state === "PENDING" ? (
                    <Button size="sm" onClick={() => run({ method: "PATCH", path: `/${c.id}/items/${it.glint.id}`, body: { approve: true } })}>
                      <Check aria-hidden /> {t("glints.collections.approve")}
                    </Button>
                  ) : null}
                  <Button size="sm" variant="ghost" onClick={() => run({ method: "DELETE", path: `/${c.id}/items/${it.glint.id}` })}>
                    <Trash2 aria-hidden /> {t("glints.collections.removeItem")}
                  </Button>
                </div>
              ) : null}
            </li>
          ))}
        </ol>
      )}
      <CommentsSheet glint={comments} onClose={() => setComments(null)} />
      <p className="text-center">
        <Link href="/app/glints/collections" className={buttonVariants({ variant: "link", size: "sm" })}>
          {t("glints.collections.title")}
        </Link>
      </p>
    </div>
  );
}
