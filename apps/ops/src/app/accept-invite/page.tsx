"use client";

import Link from "next/link";
import { useState, type FormEvent } from "react";
import { encode } from "uqr";

import { Button, Center, useErrorText } from "@/components/ui";
import { useT } from "@/i18n";
import { post } from "@/lib/api";

/** A QR drawn in this page: the TOTP secret goes to no other service. */
function Qr({ text, label }: { text: string; label: string }) {
  const { data, size } = encode(text, { ecc: "M", border: 2 });
  const d = data.flatMap((row, y) => row.flatMap((on, x) => (on ? [`M${x} ${y}h1v1h-1z`] : []))).join("");
  return (
    <svg viewBox={`0 0 ${size} ${size}`} role="img" aria-label={label} className="mx-auto size-48 rounded bg-white">
      <path d={d} fill="#000" />
    </svg>
  );
}

/** Redeem an invitation or an MFA reset: password, authenticator, recovery codes. */
export default function AcceptInvite() {
  const { t } = useT();
  const errorText = useErrorText();
  const [uri, setUri] = useState("");
  const [codes, setCodes] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    try {
      if (!uri) {
        const r = await post<{ totp_uri: string }>("/api/auth/invite", { invite_token: String(f.get("token")).trim(), password: f.get("password") });
        setUri(r.body.totp_uri);
      } else {
        const r = await post<{ recovery_codes: string[] }>("/api/auth/enrol", { code: String(f.get("code")).trim() });
        setCodes(r.body.recovery_codes);
      }
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  let secret = "";
  try {
    secret = uri ? (new URL(uri).searchParams.get("secret") ?? "") : "";
  } catch {}

  if (codes.length > 0)
    return (
      <Center>
        <div className="w-full max-w-sm space-y-4 rounded-xl border bg-surface p-6">
          <h1 className="text-lg font-bold">{t("invite.codes")}</h1>
          <p className="text-[13px] text-muted">{t("invite.codes.d")}</p>
          <ul className="grid grid-cols-2 gap-2 font-mono text-[13px]">
            {codes.map((c) => (
              <li key={c}>{c}</li>
            ))}
          </ul>
          <Link href="/login" className="block text-center text-[13px] text-accent hover:underline">
            {t("invite.done")}
          </Link>
        </div>
      </Center>
    );

  return (
    <Center>
      <form onSubmit={submit} className="w-full max-w-sm space-y-4 rounded-xl border bg-surface p-6">
        <h1 className="text-lg font-bold">{t(uri ? "invite.mfa" : "invite.title")}</h1>
        {uri ? (
          <>
            <p className="text-[13px] text-muted">{t("invite.mfa.d")}</p>
            <Qr text={uri} label={t("invite.qr")} />
            <p className="text-center font-mono text-xs break-all">{secret.match(/.{1,4}/g)?.join(" ")}</p>
            <label className="block text-xs text-muted">
              {t("login.totp")}
              <input key="code" name="code" required autoFocus inputMode="numeric" autoComplete="one-time-code" maxLength={16} className="field mt-1 font-mono tracking-widest" />
            </label>
          </>
        ) : (
          <>
            <p className="text-[13px] text-muted">{t("invite.d")}</p>
            <label className="block text-xs text-muted">
              {t("invite.token")}
              <input name="token" required autoFocus autoComplete="off" className="field mt-1 font-mono" />
            </label>
            <label className="block text-xs text-muted">
              {t("password")}
              <input name="password" type="password" required autoComplete="new-password" className="field mt-1" />
            </label>
          </>
        )}
        <p role="alert" className="min-h-5 text-[13px] text-bad">
          {error}
        </p>
        <Button type="submit" variant="primary" className="w-full" disabled={busy}>
          {t("continue")}
        </Button>
        <Link href="/login" className="block text-center text-[13px] text-accent hover:underline">
          {t("signin")}
        </Link>
      </form>
    </Center>
  );
}
