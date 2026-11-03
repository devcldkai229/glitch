/**
 * Invoice PAID / VOID mutations for Membership Scenario Lab.
 * Leaf module — no @/ imports (node:test).
 */

import type {
  LabEvent,
  SubscriptionPreviewState,
} from "../../data/subscription/types";

function newId(prefix: string): string {
  return `${prefix}-${Math.random().toString(36).slice(2, 10)}`;
}

function appendEvent(
  state: SubscriptionPreviewState,
  partial: Omit<LabEvent, "id" | "at">,
): LabEvent[] {
  return [
    ...state.labEvents,
    {
      id: newId("evt"),
      at: state.scenarioClock,
      ...partial,
    },
  ];
}

export function markInvoicePaid(
  state: SubscriptionPreviewState,
  invoiceId: string,
  eventKey: string,
  expectedBillingEpoch?: number,
): { state: SubscriptionPreviewState; error?: string } {
  if (state.processedEventKeys.includes(eventKey)) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "markInvoicePaid",
          effect: `Duplicate event_key ${eventKey}`,
          kind: "skipped_duplicate",
          eventKey,
        }),
        notice: "Skipped duplicate payment event (simulation).",
      },
    };
  }

  const invoice = state.invoices.find((i) => i.id === invoiceId);
  if (!invoice) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "markInvoicePaid",
          effect: `Invoice ${invoiceId} not found`,
          kind: "rejected",
          eventKey,
        }),
        notice: "Invoice not found.",
      },
      error: "Invoice not found.",
    };
  }

  const sub = state.subscriptions.find((s) => s.id === invoice.subscriptionId);
  if (
    expectedBillingEpoch != null &&
    sub &&
    expectedBillingEpoch < sub.billingEpoch
  ) {
    return {
      state: {
        ...state,
        processedEventKeys: [...state.processedEventKeys, eventKey],
        labEvents: appendEvent(state, {
          action: "markInvoicePaid",
          effect: `Stale epoch ${expectedBillingEpoch} < ${sub.billingEpoch}`,
          kind: "ignored_stale",
          eventKey,
        }),
        notice: "Ignored stale billing_epoch event (simulation).",
      },
    };
  }

  if (invoice.status === "PAID") {
    return {
      state: {
        ...state,
        processedEventKeys: [...state.processedEventKeys, eventKey],
        labEvents: appendEvent(state, {
          action: "markInvoicePaid",
          effect: "Already PAID",
          kind: "skipped_duplicate",
          eventKey,
        }),
        notice: "Invoice already PAID.",
      },
    };
  }

  if (invoice.status === "VOID") {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "markInvoicePaid",
          effect: "Cannot pay VOID invoice",
          kind: "rejected",
          eventKey,
        }),
        notice: "Cannot mark VOID invoice as PAID.",
      },
      error: "Cannot mark VOID invoice as PAID.",
    };
  }

  return {
    state: {
      ...state,
      invoices: state.invoices.map((i) =>
        i.id === invoiceId
          ? { ...i, status: "PAID" as const, paidAt: state.scenarioClock }
          : i,
      ),
      processedEventKeys: [...state.processedEventKeys, eventKey],
      labEvents: appendEvent(state, {
        action: "markInvoicePaid",
        effect: `Invoice ${invoice.invoiceNumber} → PAID`,
        kind: "applied",
        eventKey,
      }),
      notice: "Invoice marked PAID (SIMULATION ONLY).",
    },
  };
}

export function voidInvoice(
  state: SubscriptionPreviewState,
  invoiceId: string,
  eventKey: string,
  expectedBillingEpoch?: number,
): { state: SubscriptionPreviewState; error?: string } {
  if (state.processedEventKeys.includes(eventKey)) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "voidInvoice",
          effect: `Duplicate event_key ${eventKey}`,
          kind: "skipped_duplicate",
          eventKey,
        }),
        notice: "Skipped duplicate void event (simulation).",
      },
    };
  }

  const invoice = state.invoices.find((i) => i.id === invoiceId);
  if (!invoice) {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "voidInvoice",
          effect: `Invoice ${invoiceId} not found`,
          kind: "rejected",
          eventKey,
        }),
        notice: "Invoice not found.",
      },
      error: "Invoice not found.",
    };
  }

  const sub = state.subscriptions.find((s) => s.id === invoice.subscriptionId);
  if (
    expectedBillingEpoch != null &&
    sub &&
    expectedBillingEpoch < sub.billingEpoch
  ) {
    return {
      state: {
        ...state,
        processedEventKeys: [...state.processedEventKeys, eventKey],
        labEvents: appendEvent(state, {
          action: "voidInvoice",
          effect: `Stale epoch ${expectedBillingEpoch} < ${sub.billingEpoch}`,
          kind: "ignored_stale",
          eventKey,
        }),
        notice: "Ignored stale billing_epoch event (simulation).",
      },
    };
  }

  if (invoice.status === "VOID") {
    return {
      state: {
        ...state,
        processedEventKeys: [...state.processedEventKeys, eventKey],
        labEvents: appendEvent(state, {
          action: "voidInvoice",
          effect: "Already VOID",
          kind: "skipped_duplicate",
          eventKey,
        }),
        notice: "Invoice already VOID.",
      },
    };
  }

  if (invoice.status === "PAID") {
    return {
      state: {
        ...state,
        labEvents: appendEvent(state, {
          action: "voidInvoice",
          effect: "Cannot void PAID invoice",
          kind: "rejected",
          eventKey,
        }),
        notice: "Cannot void a PAID invoice in this preview.",
      },
      error: "Cannot void a PAID invoice.",
    };
  }

  return {
    state: {
      ...state,
      invoices: state.invoices.map((i) =>
        i.id === invoiceId ? { ...i, status: "VOID" as const } : i,
      ),
      processedEventKeys: [...state.processedEventKeys, eventKey],
      labEvents: appendEvent(state, {
        action: "voidInvoice",
        effect: `Invoice ${invoice.invoiceNumber} → VOID`,
        kind: "applied",
        eventKey,
      }),
      notice: "Invoice voided (SIMULATION ONLY).",
    },
  };
}
