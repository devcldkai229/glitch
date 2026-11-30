import { Suspense } from "react";

import { TopupReturn } from "@/components/live/topup-return";

/** Where PayOS sends the buyer back after a Coin top-up (GL-ADR-043). */
export default function TopupReturnPage() {
  return (
    <Suspense fallback={null}>
      <TopupReturn />
    </Suspense>
  );
}
