import axios from "axios";

export const api = axios.create({
  baseURL: process.env.NEXT_PUBLIC_API_URL || "http://api.localhost",
  headers: {
    "Content-Type": "application/json",
  },
  timeout: 20_000,
});
