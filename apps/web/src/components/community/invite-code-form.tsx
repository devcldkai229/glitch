"use client";

import { Ticket } from "lucide-react";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useT } from "@/i18n/provider";

const CODE_RE = /^[A-Za-z0-9_-]{4,128}$/;

/** Accepts a raw invite code or a pasted invite link (`…/invite/<code>`); returns the code or null. */
export function parseInviteInput(raw: string): string | null {
  const v = raw.trim();
  if (!v) return null;
  const m = v.match(/\/invite\/([^/?#\s]+)/);
  const code = m ? decodeURIComponent(m[1]) : v;
  return CODE_RE.test(code) ? code : null;
}

/** "Have an invite?" — opens the invite page, which previews the community and redeems the code. */
export function InviteCodeForm() {
  const t = useT();
  const router = useRouter();
  const [value, setValue] = useState("");
  const [invalid, setInvalid] = useState(false);

  return (
    <form
      className="mt-4"
      onSubmit={(e) => {
        e.preventDefault();
        const code = parseInviteInput(value);
        if (!code) {
          setInvalid(true);
          return;
        }
        router.push(`/invite/${encodeURIComponent(code)}`);
      }}
    >
      <label htmlFor="invite-code" className="mb-1.5 block text-sm text-glitch-muted">
        {t("discover.inviteLabel")}
      </label>
      <div className="flex flex-col gap-2 sm:flex-row">
        <div className="relative min-w-0 flex-1">
          <Ticket
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-glitch-muted"
            aria-hidden
          />
          <Input
            id="invite-code"
            value={value}
            onChange={(e) => {
              setValue(e.target.value);
              setInvalid(false);
            }}
            placeholder={t("discover.invitePlaceholder")}
            className="h-10 border-glitch-border bg-glitch-surface/60 pl-9 font-mono text-sm"
            aria-invalid={invalid}
            aria-describedby={invalid ? "invite-code-error" : undefined}
            autoComplete="off"
            spellCheck={false}
          />
        </div>
        <Button type="submit" variant="outline" className="h-10">
          {t("discover.inviteGo")}
        </Button>
      </div>
      {invalid ? (
        <p id="invite-code-error" className="mt-1.5 text-sm text-red-400" role="alert">
          {t("discover.inviteInvalid")}
        </p>
      ) : null}
    </form>
  );
}
