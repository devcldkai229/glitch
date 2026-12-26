import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  /* config options here */
  cacheComponents: true,
  // Shared TypeScript sources (libs/ts/client, GL-ADR-069) are compiled by Next.
  transpilePackages: ["@glitch/client"],
  // Baseline security headers (Traefik is not in front of Next locally).
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "X-Frame-Options", value: "DENY" },
          // Voice channels (GL-ADR-032): microphone, camera and screen capture
          // are allowed for our own origin only (no third-party frames).
          { key: "Permissions-Policy", value: "camera=(self), microphone=(self), display-capture=(self), geolocation=()" },
        ],
      },
    ];
  },
  partialPrefetching: true,
  // Every `quality` a next/image uses must be listed (Next 16 default is [75]):
  // 50 blurred backdrops, 70 topic cards, 75 default, 80 hero art.
  images: { qualities: [50, 70, 75, 80] },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
