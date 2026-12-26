"use client";

/**
 * Last resort when the root layout itself fails: no providers, styles or
 * fonts are available here, so the page is self-contained, bilingual and
 * styled inline in the GLITCH dark palette.
 */
export default function GlobalError({ error, retry }: { error: unknown; retry: () => void }) {
  const digest = error instanceof Error && "digest" in error ? String((error as Error & { digest?: string }).digest ?? "") : "";
  return (
    <html lang="en">
      <body style={{ margin: 0, minHeight: "100vh", display: "grid", placeItems: "center", background: "#0b0d12", color: "#e7e9ee", fontFamily: "system-ui, sans-serif" }}>
        <title>GLITCH</title>
        <main style={{ maxWidth: 420, padding: 24, textAlign: "center" }}>
          <h1 style={{ fontSize: 24, margin: "0 0 8px" }}>GLITCH is having trouble</h1>
          <p style={{ color: "#9aa3b2", margin: "0 0 4px" }}>Something went wrong while loading. Please try again.</p>
          <p style={{ color: "#9aa3b2", margin: "0 0 24px" }}>Đã có lỗi khi tải trang. Vui lòng thử lại.</p>
          <button
            type="button"
            onClick={() => retry()}
            style={{ background: "#7aa7ff", color: "#0b0d12", border: 0, borderRadius: 10, padding: "10px 18px", fontWeight: 600, cursor: "pointer" }}
          >
            Try again · Thử lại
          </button>
          {digest ? <p style={{ marginTop: 20, fontFamily: "monospace", fontSize: 12, color: "#6b7280" }}>Ref: {digest}</p> : null}
        </main>
      </body>
    </html>
  );
}
