/**
 * Client-side WebRTC quality reporting (GL-ADR-061). The SFU's metrics cannot
 * see what a listener behind a bad network actually receives; the browser can
 * (RTCPeerConnection getStats). Every 10 s this reads the stats of the room's
 * tracks, turns the counters into interval values, and every 30 s posts the
 * summaries to Media (POST /v1/voice/quality through the BFF gateway). Media
 * records histograms with bounded labels (context, kind, direction): no user,
 * room or channel ever leaves the browser in these reports.
 *
 * Telemetry only: failures are ignored, nothing blocks the call, and a hidden
 * tab still reports (audio keeps playing).
 */

export type QualityContext = "voice" | "live";

export type QualitySample = {
  kind: "audio" | "video";
  direction: "inbound" | "outbound";
  loss?: number;
  jitter_ms?: number;
  rtt_ms?: number;
  freezes: number;
};

/** The few RTCStats fields used (structural, so tests need no browser). */
type Stat = {
  id: string;
  type: string;
  kind?: string;
  packetsLost?: number;
  packetsReceived?: number;
  jitter?: number;
  freezeCount?: number;
  fractionLost?: number;
  roundTripTime?: number;
  currentRoundTripTime?: number;
  state?: string;
  nominated?: boolean;
};

export type Counters = Map<string, { lost: number; received: number; freezes: number }>;

const round = (v: number, digits = 4) => Math.round(v * 10 ** digits) / 10 ** digits;

/**
 * Interval summary of one stats read. prev holds the inbound counters of the
 * previous read (by stat id); it is updated in place. Returns at most one
 * sample per (kind, direction).
 */
export function summarize(stats: Iterable<Stat>, prev: Counters): QualitySample[] {
  const acc = new Map<string, { lost: number; received: number; jitter: number[]; frac: number[]; rtt: number[]; freezes: number }>();
  const bucket = (kind: string, dir: string) => {
    const k = `${kind}|${dir}`;
    let b = acc.get(k);
    if (!b) acc.set(k, (b = { lost: 0, received: 0, jitter: [], frac: [], rtt: [], freezes: 0 }));
    return b;
  };
  let pairRtt: number | undefined;
  for (const s of stats) {
    const kind = s.kind === "video" ? "video" : s.kind === "audio" ? "audio" : null;
    if (s.type === "inbound-rtp" && kind) {
      const b = bucket(kind, "inbound");
      const before = prev.get(s.id);
      const lost = Math.max(0, s.packetsLost ?? 0);
      const received = Math.max(0, s.packetsReceived ?? 0);
      const freezes = Math.max(0, s.freezeCount ?? 0);
      if (before) {
        b.lost += Math.max(0, lost - before.lost);
        b.received += Math.max(0, received - before.received);
        b.freezes += Math.max(0, freezes - before.freezes);
      }
      prev.set(s.id, { lost, received, freezes });
      if (typeof s.jitter === "number") b.jitter.push(s.jitter * 1000);
    } else if (s.type === "remote-inbound-rtp" && kind) {
      // What the SFU received from us: loss and RTT of our outbound stream.
      const b = bucket(kind, "outbound");
      if (typeof s.fractionLost === "number") b.frac.push(s.fractionLost);
      if (typeof s.roundTripTime === "number") b.rtt.push(s.roundTripTime * 1000);
    } else if (s.type === "candidate-pair" && s.nominated && s.state === "succeeded" && typeof s.currentRoundTripTime === "number") {
      pairRtt = s.currentRoundTripTime * 1000;
    }
  }
  const mean = (xs: number[]) => (xs.length ? xs.reduce((a, b) => a + b, 0) / xs.length : undefined);
  const out: QualitySample[] = [];
  for (const [k, b] of acc) {
    const [kind, direction] = k.split("|") as [QualitySample["kind"], QualitySample["direction"]];
    const s: QualitySample = { kind, direction, freezes: b.freezes };
    if (direction === "inbound") {
      if (b.lost + b.received > 0) s.loss = round(b.lost / (b.lost + b.received));
      const j = mean(b.jitter);
      if (j !== undefined) s.jitter_ms = round(j, 1);
      if (pairRtt !== undefined) s.rtt_ms = round(pairRtt, 1);
    } else {
      const f = mean(b.frac);
      if (f !== undefined) s.loss = round(Math.min(1, Math.max(0, f)));
      const r = mean(b.rtt) ?? pairRtt;
      if (r !== undefined) s.rtt_ms = round(r, 1);
    }
    // A sample with nothing measured yet (first read) is not worth sending.
    if (s.loss !== undefined || s.jitter_ms !== undefined || s.rtt_ms !== undefined) out.push(s);
  }
  return out;
}

type StatsTrack = { getRTCStatsReport(): Promise<RTCStatsReport | undefined> };
type Pub = { track?: StatsTrack | null };
export type StatsRoom = {
  remoteParticipants: Map<string, { trackPublications: Map<string, Pub> }>;
  localParticipant: { trackPublications: Map<string, Pub> };
};

const ENDPOINT = "/api/gw/media/v1/voice/quality";
const READ_MS = 10_000;
const SEND_MS = 30_000;
const MAX_SAMPLES = 16;

/** Starts reporting for one connected room; returns stop (flushes once). */
export function startQualityReporting(room: StatsRoom, context: QualityContext): () => void {
  if (typeof window === "undefined" || typeof fetch !== "function") return () => {};
  const prev: Counters = new Map();
  let pending: QualitySample[] = [];
  let stopped = false;

  const read = async () => {
    const tracks: StatsTrack[] = [];
    for (const p of room.remoteParticipants.values()) for (const pub of p.trackPublications.values()) if (pub.track) tracks.push(pub.track);
    for (const pub of room.localParticipant.trackPublications.values()) if (pub.track) tracks.push(pub.track);
    const byId = new Map<string, Stat>();
    await Promise.all(
      tracks.map(async (t) => {
        try {
          (await t.getRTCStatsReport())?.forEach((s: Stat) => byId.set(s.id, s));
        } catch {
          /* track ended between listing and reading */
        }
      }),
    );
    pending.push(...summarize(byId.values(), prev));
    if (pending.length > MAX_SAMPLES) pending = pending.slice(-MAX_SAMPLES);
  };

  const send = () => {
    if (pending.length === 0) return;
    const body = JSON.stringify({ context, samples: pending });
    pending = [];
    void fetch(ENDPOINT, { method: "POST", headers: { "Content-Type": "application/json" }, body, keepalive: true }).catch(() => {});
  };

  const readTimer = setInterval(() => void read(), READ_MS);
  const sendTimer = setInterval(send, SEND_MS);
  return () => {
    if (stopped) return;
    stopped = true;
    clearInterval(readTimer);
    clearInterval(sendTimer);
    send();
  };
}
