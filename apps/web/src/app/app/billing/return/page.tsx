import { Suspense } from "react";

import { PaymentReturn } from "@/components/subscription/payment-return";

export default function PaymentReturnPage() {
  return (
    <Suspense fallback={null}>
      <PaymentReturn />
    </Suspense>
  );
}
