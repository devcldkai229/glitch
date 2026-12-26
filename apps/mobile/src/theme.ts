/**
 * Design tokens ported from apps/web/src/app/globals.css (dark theme first).
 * Keep names in step with the web tokens so both clients read the same.
 */
export const colors = {
  bg: "#0b0d10",
  surface: "#14181f",
  surface2: "#1a1f28",
  text: "#f2f0eb",
  muted: "#8b93a7",
  accent: "#7eb6ff",
  border: "#2a303c",
  success: "#4ade80",
  warning: "#fbbf24",
  danger: "#f87171",
  mention: "#f5b14c",
  unread: "#ef4f6b",
} as const;

export const fonts = {
  display: "Syne_700Bold",
  body: "Manrope_400Regular",
  bodyMedium: "Manrope_500Medium",
  bodyBold: "Manrope_700Bold",
} as const;

export const space = { xs: 4, sm: 8, md: 12, lg: 16, xl: 24 } as const;
export const radius = { sm: 6, md: 10, lg: 16, pill: 999 } as const;
