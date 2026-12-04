import axios, { type InternalAxiosRequestConfig } from "axios";

import { renewSession } from "@/lib/bff/renew-session";

/**
 * Browser API client. In the browser every call goes to the same-origin BFF
 * gateway (`/api/gw/{service}/...`), which attaches the access token
 * from the server session; the browser never holds a token. Paths keep their
 * service prefix (`/identity/me`, `/community/v1/...`).
 */
export const api = axios.create({
  baseURL: typeof window === "undefined" ? process.env.NEXT_PUBLIC_API_URL || "http://api.localhost" : "/api/gw",
  headers: {
    "Content-Type": "application/json",
  },
  timeout: 20_000,
});

// A 401 from the gateway may only mean the access token expired: renew the
// session cookie once (lib/bff/renew-session.ts) and retry the request.
if (typeof window !== "undefined") {
  api.interceptors.response.use(undefined, async (error) => {
    const cfg = error?.config as (InternalAxiosRequestConfig & { _renewed?: boolean }) | undefined;
    if (error?.response?.status === 401 && cfg && !cfg._renewed && (await renewSession())) {
      cfg._renewed = true;
      return api.request(cfg);
    }
    throw error;
  });
}
