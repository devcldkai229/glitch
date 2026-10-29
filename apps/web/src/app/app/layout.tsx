import type { ReactNode } from "react";

/**
 * Segment layout for authenticated app routes.
 * Shell chrome is applied per-page so fixture datasets can vary (returning vs new).
 */
export default function AppSegmentLayout({
  children,
}: {
  children: ReactNode;
}) {
  return children;
}
