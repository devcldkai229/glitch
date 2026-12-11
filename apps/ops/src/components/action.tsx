"use client";

import { useQueryClient } from "@tanstack/react-query";
import { ShieldCheck, Users } from "lucide-react";
import { useId, useState } from "react";
import { toast } from "sonner";

import { Button, Modal, useErrorText, useFieldLabel } from "./ui";
import { useT } from "@/i18n";
import { ACTIONS, ROLES, type Field, type Vars } from "@/lib/actions";
import { act, ApiError, call, post, type Row } from "@/lib/api";
import { usePerms, type Session } from "@/lib/session";

/** Ask for MFA again a little before the five minutes the services allow. */
const MFA_FRESH_S = 270;
const newKey = () => crypto.randomUUID();
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export type Outcome = { body: Row; auditId: string | null };

/** The session right now; MFA freshness is never taken from an old copy. */
function useFreshMFA() {
  const qc = useQueryClient();
  const stale = (s?: Session) => !s || Date.now() / 1000 - s.me.mfa_at > MFA_FRESH_S;
  return {
    check: async () => {
      const cached = qc.getQueryData<Session>(["session"]);
      return stale(cached);
    },
    stepUp: async (code: string) => {
      await post("/api/auth/step-up", { code });
      qc.setQueryData<Session>(["session"], (await call<Session>("/api/session")).body);
    },
  };
}

/**
 * The dialog every operator action goes through: what happens, why, which
 * case, MFA when it is stale, and for a T3 action a typed confirmation that
 * sends an approval request instead of running anything.
 */
export function ActionDialog({ name, vars, subject, approval, run, tier: forcedTier, onClose, onDone }: {
  name: string;
  vars: Vars;
  /** The human name of the object, shown in the title. */
  subject?: string;
  /** Run an approved T3 action (its reason and case are the approval's). */
  approval?: { id: string; reason_code: string };
  /** A write outside the catalogue (approval decisions). */
  run?: (ctx: { reason: string; note?: string; caseId?: string; key: string }, f: Vars) => Promise<Outcome>;
  tier?: number;
  onClose: () => void;
  onDone?: (o: Outcome) => void;
}) {
  const { t, has } = useT();
  const { me, perm } = usePerms();
  const spec = ACTIONS[name];
  const qc = useQueryClient();
  const errorText = useErrorText();
  const label = useFieldLabel();
  const mfa = useFreshMFA();
  const uid = useId();

  const p = spec ? perm(spec.perm) : undefined;
  const tier = forcedTier ?? p?.tier ?? 0;
  const request = !!p?.needs_approval && !approval && !run;
  const fields = approval ? [] : (spec?.fields ?? []);

  const [f, setF] = useState<Vars>(() => Object.fromEntries(fields.map((x) => [x.name, vars[x.name] ?? (x.type === "roles" ? [] : x.type === "select" ? x.options?.[0] : "")])));
  const [reason, setReason] = useState(approval?.reason_code ?? spec?.reason ?? "");
  const [note, setNote] = useState("");
  const [caseId, setCaseId] = useState("");
  const [typed, setTyped] = useState("");
  const [needMFA, setNeedMFA] = useState(() => tier >= 2 && Date.now() / 1000 - me.mfa_at > MFA_FRESH_S);
  const [code, setCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [key] = useState(newKey);

  const title = t(`a.${name}`) + (subject ? `: ${subject}` : "");
  const confirmWord = t("confirm.word");
  const missing = fields.some((x) => !x.optional && (x.type === "roles" ? !(f[x.name] as string[]).length : !String(f[x.name] ?? "").trim()));
  const blocked =
    busy || missing || !reason || (caseId !== "" && !UUID.test(caseId.trim())) || (needMFA && code.trim().length < 6) || (request && typed.trim().toLowerCase() !== confirmWord.toLowerCase());

  async function submit() {
    setBusy(true);
    setError("");
    try {
      if (needMFA || (tier >= 2 && (await mfa.check()))) {
        if (code.trim().length < 6) {
          setNeedMFA(true);
          return;
        }
        await mfa.stepUp(code.trim());
        setNeedMFA(false);
        setCode("");
      }
      const v = { ...vars, ...f };
      const ctx = { reason, note: note.trim() || undefined, caseId: caseId.trim() || undefined, key };
      let out: Outcome;
      if (run) out = await run(ctx, v);
      else if (request) {
        out = await act("identity", "POST", "approvals", { action: spec.perm, target_ref: spec.target!(v), params: spec.params!(v) }, ctx);
        toast.success(t("approval.sent"), { description: t("approval.sent.d") });
      } else {
        out = await act(spec.service, spec.method ?? "POST", spec.path(v), spec.body?.(v), {
          ...ctx,
          approvalId: approval?.id,
          version: spec.ifMatch && typeof vars.version === "number" ? vars.version : undefined,
        });
      }
      if (!request) {
        const undo = spec?.undo && !run && perm(ACTIONS[spec.undo].perm) ? spec.undo : null;
        toast.success(t("done"), {
          description: out.auditId ? `Audit ${out.auditId.slice(0, 8)}…${out.auditId.slice(-4)}` : undefined,
          action: undo ? { label: t(`a.${undo}`), onClick: () => window.dispatchEvent(new CustomEvent("ops:action", { detail: { name: undo, vars: { ...vars, version: undefined }, subject } })) } : undefined,
        });
      }
      onClose();
      onDone?.(out);
      void qc.invalidateQueries({ queryKey: ["ops"] });
    } catch (e) {
      if (e instanceof ApiError && e.code === "step_up_required") {
        setNeedMFA(true);
        setError(t("stepup.again"));
      } else if (e instanceof ApiError && e.code === "invalid_credentials") {
        setCode("");
        setError(t("stepup.bad"));
      } else setError(errorText(e));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open onClose={onClose} title={title}>
      <form
        className="space-y-3"
        onSubmit={(e) => {
          e.preventDefault();
          if (!blocked) void submit();
        }}
      >
        {has(`a.${name}.d`) && <p className="text-[13px] text-muted">{t(`a.${name}.d`)}</p>}
        {request && (
          <p className="flex items-start gap-2 rounded-md border border-warn/50 p-2.5 text-[13px]">
            <Users className="mt-0.5 size-4 shrink-0 text-warn" aria-hidden /> {t("approval.needed")}
          </p>
        )}
        {fields.map((x) => (
          <FieldInput key={x.name} field={x} value={f[x.name]} set={(v) => setF({ ...f, [x.name]: v })} label={label(x.name)} />
        ))}
        {!approval && (
          <>
            <label className="block text-xs text-muted">
              {t("reason")} *
              <select className="field mt-1" value={reason} onChange={(e) => setReason(e.target.value)} required>
                <option value="" disabled>
                  {t("reason.pick")}
                </option>
                {me.reason_codes.map((c) => (
                  <option key={c} value={c}>
                    {t(`r.${c}`)}
                  </option>
                ))}
              </select>
            </label>
            <label className="block text-xs text-muted">
              {t("note")}
              <textarea className="field mt-1" maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
            </label>
            {tier >= 2 && (
              <label className="block text-xs text-muted">
                {t("case.link")}
                <input className="field mt-1 font-mono" value={caseId} onChange={(e) => setCaseId(e.target.value)} placeholder="uuid" autoComplete="off" />
              </label>
            )}
          </>
        )}
        {needMFA && (
          <label className="block text-xs text-muted">
            <span className="flex items-center gap-1.5">
              <ShieldCheck className="size-3.5" aria-hidden /> {t("stepup")}
            </span>
            <input className="field mt-1 font-mono tracking-widest" inputMode="numeric" autoComplete="one-time-code" value={code} onChange={(e) => setCode(e.target.value)} maxLength={64} />
          </label>
        )}
        {request && (
          <label className="block text-xs text-muted" htmlFor={`${uid}-confirm`}>
            {t("confirm.type", { word: confirmWord })}
            <input id={`${uid}-confirm`} className="field mt-1" value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" />
          </label>
        )}
        <p role="alert" aria-live="assertive" className="min-h-5 text-[13px] text-bad">
          {error}
        </p>
        <div className="flex justify-end gap-2">
          <Button autoFocus onClick={onClose}>
            {t("cancel")}
          </Button>
          <Button type="submit" variant={spec?.danger ? "danger" : "primary"} disabled={blocked}>
            {request ? t("approval.send") : t(`a.${name}`)}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function FieldInput({ field, value, set, label }: { field: Field; value: unknown; set: (v: unknown) => void; label: string }) {
  const { t, has } = useT();
  if (field.type === "roles") {
    const list = value as string[];
    return (
      <fieldset className="text-xs text-muted">
        <legend>
          {label}
          {field.optional ? "" : " *"}
        </legend>
        <div className="mt-1 grid grid-cols-2 gap-1.5">
          {ROLES.map((r) => (
            <label key={r} className="flex items-center gap-2 text-[13px] text-ink">
              <input type="checkbox" checked={list.includes(r)} onChange={(e) => set(e.target.checked ? [...list, r] : list.filter((x) => x !== r))} />
              {t(`role.${r}`)}
            </label>
          ))}
        </div>
      </fieldset>
    );
  }
  const common = { className: "field mt-1", value: String(value ?? ""), required: !field.optional };
  return (
    <label className="block text-xs text-muted">
      {label}
      {field.optional ? "" : " *"}
      {field.type === "select" ? (
        <select {...common} onChange={(e) => set(e.target.value)}>
          {field.options?.map((o) => (
            <option key={o} value={o}>
              {has(`s.${o}`) ? t(`s.${o}`) : o}
            </option>
          ))}
        </select>
      ) : field.type === "textarea" ? (
        <textarea {...common} maxLength={4000} onChange={(e) => set(e.target.value)} />
      ) : (
        <input {...common} type={field.type === "datetime" ? "datetime-local" : field.type} min={field.type === "number" ? 1 : undefined} onChange={(e) => set(e.target.value)} autoComplete="off" />
      )}
    </label>
  );
}

/** A button for one catalogue action; hidden when the operator's roles do not cover it. */
export function Action({ name, vars, subject, onDone }: { name: string; vars: Vars; subject?: string; onDone?: (o: Outcome) => void }) {
  const { t } = useT();
  const { can } = usePerms();
  const [open, setOpen] = useState(false);
  if (!can(ACTIONS[name].perm)) return null;
  return (
    <>
      <Button variant={ACTIONS[name].danger ? "danger" : "default"} onClick={() => setOpen(true)}>
        {t(`a.${name}`)}
      </Button>
      {open && <ActionDialog name={name} vars={vars} subject={subject} onClose={() => setOpen(false)} onDone={onDone} />}
    </>
  );
}
