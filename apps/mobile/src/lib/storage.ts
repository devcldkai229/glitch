/**
 * Fast synchronous key-value storage (MMKV) for non-secret data: the query
 * cache that makes the app open instantly, and small preferences. Secrets
 * (the session) stay in SecureStore.
 */
import { createMMKV } from "react-native-mmkv";

export const storage = createMMKV({ id: "glitch" });
