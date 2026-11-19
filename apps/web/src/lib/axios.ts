import axios from "axios";

/**
 * Browser API client. In the browser every call goes to the same-origin BFF
 * gateway (`/api/gw/{service}/...`), which attaches the Cognito access token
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
