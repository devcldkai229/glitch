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

/** Non-deceptive preview for routes that are not implemented yet. */
export function ShellNoticeDialog() {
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
          <DialogTitle>{notice?.title ?? "Unavailable"}</DialogTitle>
          <DialogDescription>
            {notice?.description ??
              "This action is not available in the current preview."}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button onClick={clearNotice}>Got it</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
