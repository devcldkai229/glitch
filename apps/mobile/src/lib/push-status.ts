import { create } from "zustand";
import type { PushStatus } from "./push";

/** Last push registration result, shown on the profile tab. */
export const usePushStatus = create<{ status: PushStatus | null }>(() => ({ status: null }));
