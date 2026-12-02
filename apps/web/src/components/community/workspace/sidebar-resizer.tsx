"use client";

import { useEffect, useRef } from "react";

import { useT } from "@/i18n/provider";
import {
  readSidebarWidth,
  saveSidebarWidth,
  SIDEBAR_DEFAULT,
  SIDEBAR_MAX,
  SIDEBAR_MIN,
  useUiStore,
} from "@/stores/ui-store";

/** Applies the remembered community sidebar width after mount (server render uses the default). */
export function useCommunitySidebarWidth(): number {
  const width = useUiStore((s) => s.sidebarWidth);
  const setWidth = useUiStore((s) => s.setSidebarWidth);
  useEffect(() => {
    const stored = readSidebarWidth();
    if (stored !== null) setWidth(stored);
  }, [setWidth]);
  return width;
}

/**
 * Drag handle on the community sidebar's right edge (same behaviour as the
 * navigation rail): pointer drag resizes, arrow keys step 16px, Home/End jump
 * to the limits, double-click resets to the default width.
 */
export function SidebarResizer() {
  const t = useT();
  const width = useUiStore((s) => s.sidebarWidth);
  const setWidth = useUiStore((s) => s.setSidebarWidth);
  const drag = useRef<{ x: number; w: number } | null>(null);

  function commit(px: number) {
    setWidth(px);
    saveSidebarWidth(px);
  }

  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label={t("workspace.resizeSidebar")}
      aria-valuemin={SIDEBAR_MIN}
      aria-valuemax={SIDEBAR_MAX}
      aria-valuenow={width}
      tabIndex={0}
      className="absolute top-0 right-0 z-20 h-full w-1.5 translate-x-1/2 cursor-col-resize touch-none outline-none transition-colors hover:bg-glitch-accent/40 focus-visible:bg-glitch-accent/60"
      onPointerDown={(e) => {
        // Track the drag on window: robust to re-renders and to the pointer
        // leaving the 6px handle while moving fast.
        e.preventDefault();
        drag.current = { x: e.clientX, w: width };
        document.body.style.userSelect = "none";
        document.body.style.cursor = "col-resize";
        const move = (ev: PointerEvent) => {
          if (drag.current) setWidth(drag.current.w + ev.clientX - drag.current.x);
        };
        const up = (ev: PointerEvent) => {
          window.removeEventListener("pointermove", move);
          window.removeEventListener("pointerup", up);
          window.removeEventListener("pointercancel", up);
          document.body.style.userSelect = "";
          document.body.style.cursor = "";
          if (drag.current && ev.type === "pointerup") commit(drag.current.w + ev.clientX - drag.current.x);
          drag.current = null;
        };
        window.addEventListener("pointermove", move);
        window.addEventListener("pointerup", up);
        window.addEventListener("pointercancel", up);
      }}
      onDoubleClick={() => commit(SIDEBAR_DEFAULT)}
      onKeyDown={(e) => {
        const step = { ArrowLeft: -16, ArrowRight: 16 }[e.key];
        if (step) commit(width + step);
        else if (e.key === "Home") commit(SIDEBAR_MIN);
        else if (e.key === "End") commit(SIDEBAR_MAX);
        else return;
        e.preventDefault();
      }}
    />
  );
}
