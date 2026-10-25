"use client";

import { useEffect } from "react";

import { useProfileDemoStore } from "@/stores/profile-demo-store";

export function ProfilePreviewBanner() {
  const notice = useProfileDemoStore((s) => s.previewNotice);
  const clearNotice = useProfileDemoStore((s) => s.clearNotice);

  useEffect(() => {
    if (!notice) return;
    const t = window.setTimeout(() => clearNotice(), 5000);
    return () => window.clearTimeout(t);
  }, [notice, clearNotice]);

  if (!notice) return null;

  return (
    <div
      role="status"
      className="rounded-lg border border-glitch-accent/30 bg-glitch-accent/10 px-3 py-2 text-sm text-glitch-text"
    >
      {notice}
    </div>
  );
}
