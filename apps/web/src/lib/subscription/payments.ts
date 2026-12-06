/**
 * Payments through the BFF gateway (GL-ADR-028): saved cards, invoice
 * checkout (PayOS or card) and payment status. The card number and CVC go
 * once to the Subscription service, which keeps only brand/last4/expiry.
 */

export type CardWire = {
  id: string;
  brand: string;
  last4: string;
  exp_month: number;
  exp_year: number;
  holder_name: string;
  is_default: boolean;
  created_at: string;
};

export type PaymentWire = {
  id: string;
  invoice_id: string;
  provider: "PAYOS" | "CARD";
  status: "PENDING" | "SUCCEEDED" | "FAILED" | "EXPIRED" | "CANCELLED";
  amount_minor: number;
  currency: string;
  checkout_url?: string;
  qr_code?: string;
  failure_code?: string;
  expires_at: string | null;
};

export const GW = "/api/gw/subscription/v1";

/** "4242424242424242" → "4242 4242 4242 4242" (Amex 4-6-5). */
export function formatCardNumber(raw: string): string {
  const d = raw.replace(/\D/g, "").slice(0, 19);
  if (/^3[47]/.test(d)) return [d.slice(0, 4), d.slice(4, 10), d.slice(10, 15)].filter(Boolean).join(" ");
  return d.replace(/(.{4})/g, "$1 ").trim();
}

/** "0731" / "07/31" → "07/31" while typing. */
export function formatExpiry(raw: string): string {
  const d = raw.replace(/\D/g, "").slice(0, 4);
  return d.length <= 2 ? d : `${d.slice(0, 2)}/${d.slice(2)}`;
}

/** "07/31" → {month: 7, year: 2031}; null when incomplete. */
export function parseExpiry(v: string): { month: number; year: number } | null {
  const m = /^(\d{2})\/(\d{2})$/.exec(v.trim());
  if (!m) return null;
  return { month: Number(m[1]), year: 2000 + Number(m[2]) };
}

/** Luhn check for instant feedback (the server validates again). */
export function luhnOk(raw: string): boolean {
  const d = raw.replace(/\D/g, "");
  if (d.length < 12 || d.length > 19) return false;
  let sum = 0;
  let dbl = false;
  for (let i = d.length - 1; i >= 0; i--) {
    let n = d.charCodeAt(i) - 48;
    if (dbl) {
      n *= 2;
      if (n > 9) n -= 9;
    }
    sum += n;
    dbl = !dbl;
  }
  return sum % 10 === 0;
}

/** Brand shown as the user types (display only). */
export function brandOf(raw: string): "VISA" | "MASTERCARD" | "AMEX" | "JCB" | "NAPAS" | null {
  const d = raw.replace(/\D/g, "");
  if (/^4/.test(d)) return "VISA";
  if (/^(5[1-5]|2(2[2-9]|[3-6]\d|7[01]|720))/.test(d)) return "MASTERCARD";
  if (/^3[47]/.test(d)) return "AMEX";
  if (/^35(2[89]|[3-8]\d)/.test(d)) return "JCB";
  if (/^9704/.test(d)) return "NAPAS";
  return null;
}

/** i18n key for a finished or failed payment. */
export function paymentOutcomeKey(p: Pick<PaymentWire, "status" | "failure_code">): string {
  switch (p.status) {
    case "SUCCEEDED":
      return "checkout.succeeded";
    case "PENDING":
      return "checkout.pending";
    case "CANCELLED":
      return "checkout.cancelledByPayer";
    case "EXPIRED":
      return "checkout.expired";
    default:
      if (p.failure_code === "insufficient_funds") return "checkout.insufficientFunds";
      if (p.failure_code === "card_declined" || p.failure_code === "expired_card") return "checkout.declined";
      return "checkout.failed";
  }
}
