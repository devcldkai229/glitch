"use client";

import { useQueryClient } from "@tanstack/react-query";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState, type FormEvent } from "react";

import { Button, Center, useErrorText } from "@/components/ui";
import { useT } from "@/i18n";
import { ApiError, post } from "@/lib/api";

/** Only a path of this console may be returned to. */
const safeNext = (v: string | null) => (v && /^\/(?![/\\])/.test(v) ? v : "/");

function Login() {
  const { t } = useT();
  const params = useSearchParams();
  const router = useRouter();
  const qc = useQueryClient();
  const errorText = useErrorText();
  const [step, setStep] = useState<"password" | "totp" | "recovery">("password");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const reason = params.get("reason");

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const f = new FormData(e.currentTarget);
    setBusy(true);
    setError("");
    try {
      if (step === "password") {
        await post("/api/auth/login", { email: String(f.get("email")).trim(), password: f.get("password") });
        setStep("totp");
      } else {
        await post("/api/auth/verify", { code: String(f.get("code")).trim(), recovery: step === "recovery" });
        qc.clear();
        router.replace(safeNext(params.get("next")));
      }
    } catch (err) {
      setError(errorText(err));
      if (err instanceof ApiError && err.code === "ticket_expired") setStep("password");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Center>
      <form onSubmit={submit} className="w-full max-w-sm space-y-4 rounded-xl border bg-surface p-6">
        <h1 className="text-lg font-bold">GLITCH Ops</h1>
        {reason && ["idle", "ended", "out"].includes(reason) && <p className="text-[13px] text-muted">{t(`login.${reason}`)}</p>}
        {step === "password" ? (
          <>
            <label className="block text-xs text-muted">
              Email
              <input key="email" name="email" type="email" required autoFocus autoComplete="username" className="field mt-1" />
            </label>
            <label className="block text-xs text-muted">
              {t("password")}
              <input name="password" type="password" required autoComplete="current-password" className="field mt-1" />
            </label>
          </>
        ) : (
          <label className="block text-xs text-muted">
            {t(step === "totp" ? "login.totp" : "login.recovery")}
            <input key={step} name="code" required autoFocus autoComplete="one-time-code" inputMode={step === "totp" ? "numeric" : "text"} maxLength={64} className="field mt-1 font-mono tracking-widest" />
          </label>
        )}
        <p role="alert" className="min-h-5 text-[13px] text-bad">
          {error}
        </p>
        <Button type="submit" variant="primary" className="w-full" disabled={busy}>
          {t(step === "password" ? "continue" : "signin")}
        </Button>
        {step === "password" ? (
          <Link href="/accept-invite" className="block text-center text-[13px] text-accent hover:underline">
            {t("login.invite")}
          </Link>
        ) : (
          <button type="button" className="block w-full text-center text-[13px] text-accent hover:underline" onClick={() => setStep(step === "totp" ? "recovery" : "totp")}>
            {t(step === "totp" ? "login.use_recovery" : "login.use_totp")}
          </button>
        )}
      </form>
    </Center>
  );
}

export default function LoginPage() {
  return (
    <Suspense>
      <Login />
    </Suspense>
  );
}
