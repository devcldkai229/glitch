"use client";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { formatIsoDate } from "@/lib/subscription/format";
import { useSubscriptionPreviewStore } from "@/stores/subscription-preview-store";

export function CancellationDialog({
  open,
  onOpenChange,
  subscriptionId,
  periodEnd,
}: {
  open: boolean;
  onOpenChange: (v: boolean) => void;
  subscriptionId: string;
  periodEnd: string;
}) {
  const cancelSubscription = useSubscriptionPreviewStore(
    (s) => s.cancelSubscription,
  );

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="border-glitch-border bg-glitch-bg">
        <DialogHeader>
          <DialogTitle>Cancel at period end?</DialogTitle>
          <DialogDescription>
            You keep access until {formatIsoDate(periodEnd)}. This only updates
            local preview state — no billing provider is contacted.
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Keep plan
          </Button>
          <Button
            type="button"
            variant="destructive"
            onClick={() => {
              cancelSubscription(subscriptionId);
              onOpenChange(false);
            }}
          >
            Schedule cancellation
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
