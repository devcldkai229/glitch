"use client";

import { IconBrandGithub } from "@tabler/icons-react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ArrowLeft, ExternalLink, Loader2, Lock } from "lucide-react";
import { useRouter } from "next/navigation";
import { type ReactNode, useState, useSyncExternalStore } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/common/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useT } from "@/i18n/provider";
import { BffError } from "@/lib/bff/client";
import { bindGithubRepo, getPickRepos, type PickRepo } from "@/lib/lens/api";
import { isGithubUrl, parseGlobs, parsePickFragment, RETURN_KEY, safeReturnPath } from "@/lib/lens/flow";
import { cn } from "@/lib/utils";

import { lensErrorKey } from "./lens-errors";

type Pick = { pick: string; channel: string };

function readReturn(): string {
  try {
    return safeReturnPath(window.sessionStorage.getItem(RETURN_KEY)) ?? "/app";
  } catch {
    return "/app";
  }
}

type Landing = { state: Pick | { error: string }; back: string };
let landing: Landing | null = null;

/**
 * Reads the fragment once per page load, then drops the token from the
 * address bar and history. Cached so every snapshot is the same object.
 */
function readLanding(): Landing {
  if (!landing) {
    const parsed = parsePickFragment(window.location.hash);
    window.history.replaceState(null, "", window.location.pathname);
    landing = { state: parsed ?? { error: "invalid_state" }, back: readReturn() };
  }
  return landing;
}

const noSubscribe = () => () => {};

/** GitHub repo picker (AI-9 C1): the BFF callback lands here with `#pick=…&channel=…`. */
export function LensGithubPicker() {
  const t = useT();
  const router = useRouter();
  const land = useSyncExternalStore<Landing | null>(noSubscribe, readLanding, () => null);
  const state: Pick | { error: string } | "loading" = land ? land.state : "loading";
  const back = land?.back ?? "/app";

  const pick = state !== "loading" && "pick" in state ? state : null;
  const repos = useQuery({
    queryKey: ["lens", "pick", pick?.pick],
    queryFn: ({ signal }) => getPickRepos(pick!.pick, signal),
    enabled: pick !== null,
    staleTime: Infinity,
    retry: false,
  });

  const [repoId, setRepoId] = useState<number | null>(null);
  const [branch, setBranch] = useState("");
  const [globs, setGlobs] = useState("");
  const [agreed, setAgreed] = useState(false);
  const selected = repos.data?.items.find((r) => r.repo_id === repoId) ?? null;

  const bind = useMutation({
    mutationFn: (r: PickRepo) =>
      bindGithubRepo(pick!.channel, {
        pick_token: pick!.pick,
        repo_id: r.repo_id,
        branch: branch.trim() || r.default_branch,
        path_globs: parseGlobs(globs),
      }),
    onSuccess: () => {
      toast.success(t("lens.picker.connected"));
      try {
        window.sessionStorage.removeItem(RETURN_KEY);
      } catch {
        /* ignore */
      }
      router.push(back);
    },
    onError: (e) => toast.error(t(e instanceof BffError ? lensErrorKey(e.code, e.status) : "lens.actionFailed")),
  });

  const backLink = (
    <Button variant="ghost" size="sm" className="gap-1.5" onClick={() => router.push(back)}>
      <ArrowLeft className="size-4" aria-hidden />
      {t("lens.picker.back")}
    </Button>
  );

  let body: ReactNode;
  if (state === "loading" || (pick && repos.isPending)) {
    body = (
      <p className="flex items-center gap-2 text-sm text-glitch-muted">
        <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden />
        {t("lens.picker.loading")}
      </p>
    );
  } else if ("error" in state) {
    body = <ErrorState compact title={t(lensErrorKey(state.error))} />;
  } else if (repos.isError) {
    const e = repos.error;
    body = <ErrorState compact title={t(e instanceof BffError && e.status === 404 ? "lens.errors.invalid_state" : lensErrorKey(e instanceof BffError ? e.code : undefined))} />;
  } else {
    const data = repos.data!;
    body = (
      <form
        className="space-y-5"
        onSubmit={(e) => {
          e.preventDefault();
          if (selected && selected.allowed_here && agreed) bind.mutate(selected);
        }}
      >
        {data.items.length === 0 ? (
          <p className="rounded-lg border border-dashed border-glitch-border/60 px-4 py-6 text-center text-sm text-glitch-muted">
            {t("lens.picker.none")}
          </p>
        ) : (
          <fieldset className="space-y-1.5">
            <legend className="sr-only">{t("lens.picker.title")}</legend>
            {data.items.map((r) => (
              <label
                key={r.repo_id}
                className={cn(
                  "flex cursor-pointer items-center gap-3 rounded-lg border border-glitch-border/60 px-3 py-2 text-sm has-[:checked]:border-glitch-accent has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-glitch-accent",
                  !r.allowed_here && "cursor-not-allowed opacity-60",
                )}
              >
                <input
                  type="radio"
                  name="repo"
                  className="accent-[var(--glitch-accent)]"
                  disabled={!r.allowed_here}
                  checked={repoId === r.repo_id}
                  onChange={() => {
                    setRepoId(r.repo_id);
                    setBranch(r.default_branch);
                  }}
                />
                <IconBrandGithub className="size-4 shrink-0 text-glitch-muted" aria-hidden />
                <span className="min-w-0 flex-1 truncate font-medium text-glitch-text">{r.full_name}</span>
                {r.private ? (
                  <span className="inline-flex shrink-0 items-center gap-1 text-[11px] text-glitch-muted">
                    <Lock className="size-3" aria-hidden />
                    {t("lens.picker.privateBadge")}
                  </span>
                ) : null}
                {!r.allowed_here ? <span className="shrink-0 text-[11px] text-glitch-muted">{t("lens.picker.notAllowed")}</span> : null}
              </label>
            ))}
          </fieldset>
        )}

        {data.install_url && isGithubUrl(data.install_url) ? (
          <a
            href={data.install_url}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-xs text-glitch-accent hover:underline"
          >
            {t("lens.picker.install")}
            <ExternalLink className="size-3" aria-hidden />
          </a>
        ) : null}

        {selected ? (
          <div className="space-y-3">
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-glitch-muted">{t("lens.picker.branch")}</span>
              <Input value={branch} maxLength={255} onChange={(e) => setBranch(e.target.value)} className="h-9 text-sm" />
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs font-medium text-glitch-muted">{t("lens.picker.globs")}</span>
              <Input
                value={globs}
                maxLength={2000}
                placeholder="docs/**, *.md"
                onChange={(e) => setGlobs(e.target.value)}
                className="h-9 text-sm"
              />
              <span className="block text-[11px] text-glitch-muted">{t("lens.picker.globsHint")}</span>
            </label>
            <label className="flex items-start gap-2 text-xs text-glitch-text">
              <input
                type="checkbox"
                className="mt-0.5 size-4 shrink-0 accent-[var(--glitch-accent)]"
                checked={agreed}
                onChange={(e) => setAgreed(e.target.checked)}
              />
              <span>{t("lens.picker.consent")}</span>
            </label>
            <Button type="submit" disabled={!agreed || !selected.allowed_here || bind.isPending}>
              {bind.isPending ? <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden /> : null}
              {t("lens.picker.connect")}
            </Button>
          </div>
        ) : null}
      </form>
    );
  }

  return (
    <main className="mx-auto w-full max-w-xl space-y-5 px-4 py-8">
      {backLink}
      <header className="space-y-1">
        <h1 className="flex items-center gap-2 font-display text-xl font-semibold text-glitch-text">
          <IconBrandGithub className="size-5" aria-hidden />
          {t("lens.picker.title")}
        </h1>
        <p className="text-sm text-glitch-muted">{t("lens.picker.subtitle")}</p>
      </header>
      <section aria-live="polite">{body}</section>
    </main>
  );
}
