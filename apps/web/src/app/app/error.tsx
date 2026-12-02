"use client";

import { SegmentErrorView } from "@/components/common/page-fallbacks";

/** A page under /app failed to render: keep the shell, offer retry. */
export default function AppError({ error, retry }: { error: unknown; retry: () => void }) {
  return <SegmentErrorView error={error} retry={retry} />;
}
