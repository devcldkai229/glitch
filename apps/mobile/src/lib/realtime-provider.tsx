/**
 * Owns the app's RealtimeConnection while signed in and applies its work in
 * batches: frames are collected and flushed once per animation frame after a
 * short quiet window (120 ms), so a busy channel re-renders a few times per
 * second at most, never once per message.
 */
import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { Trigger } from "@glitch/client/cosmetics/types";
import type { ServerFrame } from "@glitch/client/realtime/routing";
import { catchUp, refreshWindow } from "./history";
import { queryClient } from "./query";
import { useFx } from "./fx";
import { coalesce, planFrame, type Work } from "./realtime-plan";
import { RealtimeConnection, type ConnectionState } from "./realtime";
import { useAuth } from "./session";
import { sweepTyping, useTyping } from "./typing";

const QUIET_MS = 120;

function makeBatcher() {
  let queue: Work[] = [];
  let timer: ReturnType<typeof setTimeout> | null = null;
  const flush = () => {
    timer = null;
    const work = coalesce(queue);
    queue = [];
    requestAnimationFrame(() => {
      for (const w of work) {
        switch (w.kind) {
          case "catchUp":
            void catchUp(w.channelId).catch(() => undefined);
            break;
          case "window":
            void refreshWindow(w.channelId, w.seq).catch(() => undefined);
            break;
          case "invalidate": {
            const [root, id] = w.key.split(":");
            void queryClient.invalidateQueries({ queryKey: id ? [root, id] : [root] });
            break;
          }
          case "typingDone":
            useTyping.getState().clear(w.channelId, w.userId);
            break;
          default:
            break;
        }
      }
    });
  };
  return (work: Work[]) => {
    if (work.length === 0) return;
    queue.push(...work);
    if (!timer) timer = setTimeout(flush, QUIET_MS);
  };
}

const Ctx = createContext<RealtimeConnection | null>(null);

export function RealtimeProvider({ children }: { children: ReactNode }) {
  const signedIn = useAuth((s) => s.status === "signed-in");
  const connection = useMemo(() => {
    if (!signedIn) return null;
    const schedule = makeBatcher();
    const conn: RealtimeConnection = new RealtimeConnection((f: ServerFrame) => {
      const work = planFrame(f);
      for (const w of work) {
        if (w.kind === "typing") useTyping.getState().add(w.channelId, w.userId);
        if (w.kind === "revoked") conn.forget(w.channelIds, w.communityIds);
        if (w.kind === "fx") useFx.getState().push(w.trigger as unknown as Trigger);
      }
      schedule(work.filter((w) => w.kind !== "typing" && w.kind !== "revoked" && w.kind !== "fx"));
    });
    return conn;
  }, [signedIn]);

  useEffect(() => {
    if (!connection) return;
    connection.start();
    const sweep = setInterval(sweepTyping, 2_000);
    return () => {
      clearInterval(sweep);
      connection.stop();
    };
  }, [connection]);

  return <Ctx.Provider value={connection}>{children}</Ctx.Provider>;
}

export function useRealtime(): RealtimeConnection | null {
  return useContext(Ctx);
}

/** Follows a channel while the calling screen is mounted. */
export function useFollowChannel(channelId: string | undefined): void {
  const conn = useRealtime();
  useEffect(() => {
    if (!conn || !channelId) return;
    return conn.followChannel(channelId);
  }, [conn, channelId]);
}

export function useConnectionState(): ConnectionState {
  const conn = useRealtime();
  const [state, setState] = useState<ConnectionState>(conn?.current ?? "idle");
  useEffect(() => (conn ? conn.onState(setState) : undefined), [conn]);
  return state;
}
