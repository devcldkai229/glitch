"use client";

import { useShell } from "@/components/app-shell/shell-context";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { useT } from "@/i18n/provider";

/** Explains features that are not available yet (e.g. direct messages). */
export function ShellNoticeDialog() {
  const t = useT();
  const { notice, clearNotice } = useShell();

  return (
    <Dialog
      open={Boolean(notice)}
      onOpenChange={(open) => {
        if (!open) clearNotice();
      }}
    >
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>{notice?.title ?? t("shellNotice.title")}</DialogTitle>
          <DialogDescription>
            {notice?.description ??
              t("shellNotice.body")}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button onClick={clearNotice}>{t("shellNotice.ok")}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
