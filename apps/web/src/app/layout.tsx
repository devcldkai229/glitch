import type { Metadata } from "next";
import { Be_Vietnam_Pro, Geist_Mono, Manrope, Syne } from "next/font/google";
import { Suspense, type ReactNode } from "react";

import { LocaleRoot } from "@/i18n/locale-root";
import { AppProviders } from "@/providers/app-providers";

import "./globals.css";

const syne = Syne({
  variable: "--font-syne",
  subsets: ["latin"],
  weight: ["500", "600", "700", "800"],
});

/** Headings: Syne has no Vietnamese glyphs, so it is kept for the wordmark only. */
const beVietnam = Be_Vietnam_Pro({
  variable: "--font-be-vietnam",
  subsets: ["latin", "vietnamese"],
  weight: ["500", "600", "700", "800"],
});

const manrope = Manrope({
  variable: "--font-manrope",
  subsets: ["latin", "vietnamese"],
  weight: ["400", "500", "600", "700"],
});

const geistMono = Geist_Mono({
  variable: "--font-geist-mono",
  subsets: ["latin"],
});

export const metadata: Metadata = {
  title: {
    default: "GLITCH — Make room for your people",
    template: "%s · GLITCH",
  },
  description:
    "GLITCH is an AI-native, real-time community platform. Build communities around what matters, keep conversations organized, and connect in real time.",
  openGraph: {
    title: "GLITCH — Make room for your people",
    description:
      "Build communities around what matters. Keep conversations organized, connect in real time, and give great ideas a place to grow.",
    type: "website",
    siteName: "GLITCH",
  },
  twitter: {
    card: "summary_large_image",
    title: "GLITCH — Make room for your people",
    description:
      "Build communities around what matters. Keep conversations organized, connect in real time.",
  },
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html
      lang="en"
      // next-themes sets the theme class before paint (dark by default).
      suppressHydrationWarning
      className={`${syne.variable} ${beVietnam.variable} ${manrope.variable} ${geistMono.variable} h-full antialiased`}
    >
      <body className="flex min-h-full flex-col bg-glitch-bg text-glitch-text">
        <AppProviders>
          {/* The locale is per request (cookie); everything below streams after it. */}
          <Suspense fallback={null}>
            <LocaleRoot>{children}</LocaleRoot>
          </Suspense>
        </AppProviders>
      </body>
    </html>
  );
}
