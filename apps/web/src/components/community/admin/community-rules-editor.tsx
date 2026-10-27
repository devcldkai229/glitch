"use client";

import { useState } from "react";
import { GripVertical, Plus, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { CommunityWorld } from "@/data/community/types";
import { draftFromMeta } from "@/lib/community/admin-settings";
import { canManageCommunity } from "@/lib/community/permissions";
import { actorLabelForPersona } from "@/lib/community/persona-actor";
import { useCommunityAdminStore } from "@/stores/community-admin-store";
import { useCommunityPeopleStore } from "@/stores/community-people-store";
import { useCommunityWorkspaceStore } from "@/stores/community-workspace-store";

export function CommunityRulesEditor({
  community,
}: {
  community: CommunityWorld;
}) {
  return <CommunityRulesEditorInner key={community.id} community={community} />;
}

function CommunityRulesEditorInner({
  community,
}: {
  community: CommunityWorld;
}) {
  const persona = useCommunityWorkspaceStore((s) => s.persona);
  const ensure = useCommunityAdminStore((s) => s.ensureBundle);
  const saveSettings = useCommunityAdminStore((s) => s.saveSettings);
  const meta = useCommunityAdminStore(
    (s) => s.bundles[community.id]?.meta ?? ensure(community.id).meta,
  );
  const peopleEnsure = useCommunityPeopleStore((s) => s.ensureBundle);
  const members = useCommunityPeopleStore(
    (s) => s.bundles[community.id]?.members ?? peopleEnsure(community.id).members,
  );

  const [rules, setRules] = useState<string[]>(() => [...meta.rules]);

  const allowed = canManageCommunity(persona) || persona === "owner";
  const readOnly = !allowed || meta.lifecycleState !== "ACTIVE";

  function move(i: number, dir: -1 | 1) {
    const j = i + dir;
    if (j < 0 || j >= rules.length) return;
    setRules((prev) => {
      const next = [...prev];
      const tmp = next[i]!;
      next[i] = next[j]!;
      next[j] = tmp;
      return next;
    });
  }

  function onSave() {
    const draft = { ...draftFromMeta(meta), rules };
    const label = actorLabelForPersona(persona, members, meta.ownerUserId);
    saveSettings(community.id, draft, label);
  }

  return (
    <div className="mx-auto max-w-xl space-y-6 px-4 py-6 sm:px-6">
      <div>
        <h1 className="font-display text-2xl font-semibold text-glitch-text">
          Rules
        </h1>
        <p className="mt-1 text-sm text-glitch-muted">
          Community guidelines shown on preview surfaces.
        </p>
      </div>

      {!allowed ? (
        <p className="text-sm text-glitch-muted">Requires MANAGE_COMMUNITY.</p>
      ) : null}

      <ul className="space-y-2">
        {rules.map((rule, i) => (
          <li
            key={i}
            className="flex items-start gap-2 rounded-lg border border-glitch-border/70 px-2 py-2"
          >
            <div className="flex flex-col gap-0.5 pt-1">
              <button
                type="button"
                disabled={readOnly || i === 0}
                aria-label="Move up"
                className="text-glitch-muted disabled:opacity-30"
                onClick={() => move(i, -1)}
              >
                <GripVertical className="size-4" />
              </button>
            </div>
            <Input
              value={rule}
              disabled={readOnly}
              onChange={(e) =>
                setRules((prev) =>
                  prev.map((r, idx) => (idx === i ? e.target.value : r)),
                )
              }
              className="border-glitch-border bg-glitch-bg"
            />
            <Button
              type="button"
              variant="ghost"
              size="icon-sm"
              disabled={readOnly}
              aria-label="Remove rule"
              onClick={() => setRules((prev) => prev.filter((_, idx) => idx !== i))}
            >
              <Trash2 className="size-4" />
            </Button>
          </li>
        ))}
      </ul>

      <div className="flex flex-wrap gap-2">
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={readOnly}
          onClick={() => setRules((prev) => [...prev, "New rule"])}
        >
          <Plus className="size-4" />
          Add rule
        </Button>
        {allowed ? (
          <Button type="button" size="sm" disabled={readOnly} onClick={onSave}>
            Save rules
          </Button>
        ) : null}
      </div>

      <div className="rounded-xl border border-glitch-border/60 bg-glitch-surface/30 p-4">
        <p className="text-xs font-medium uppercase tracking-wide text-glitch-muted">
          Preview
        </p>
        <ol className="mt-2 list-decimal space-y-1 pl-5 text-sm text-glitch-text">
          {rules.filter(Boolean).map((r, i) => (
            <li key={i}>{r}</li>
          ))}
        </ol>
      </div>
    </div>
  );
}
