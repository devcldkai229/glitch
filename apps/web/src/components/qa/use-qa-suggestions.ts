"use client";

import { useQuery } from "@tanstack/react-query";
import { useCallback, useEffect, useMemo, useState } from "react";

import { mySuggestions, QA_SUGGESTION_EVENT, type QaSuggestionEvent, type QaSuggestionWire } from "@/lib/qa/api";

type EventDetail = QaSuggestionEvent & { channelId?: string };

function fromEvent(d: EventDetail, channelId: string): QaSuggestionWire {
  return {
    id: d.suggestion_id,
    message_id: d.message_id,
    channel_id: channelId,
    mode: d.mode,
    answer_md: d.answer_md,
    confidence: d.confidence,
    sources: d.sources ?? [],
    card_ids: [],
    bot_message_id: null,
    state: "DELIVERED",
    created_at: new Date().toISOString(),
    is_asker: true,
  };
}

/**
 * The caller's private suggestion cards in a channel, keyed by question
 * message id: the last day's from Q&A on open (survives a reload) plus the
 * ones pushed live as `qa.suggestion`. Q&A being down only hides the cards.
 */
export function useQaSuggestions(channelId: string) {
  const mine = useQuery({
    queryKey: ["qa", "mine", channelId],
    queryFn: async () => (await mySuggestions(channelId)).items,
    retry: false,
    staleTime: 60_000,
  });
  const [live, setLive] = useState<QaSuggestionWire[]>([]);
  const [hidden, setHidden] = useState<ReadonlySet<string>>(() => new Set());

  useEffect(() => {
    function onSuggestion(e: Event) {
      const d = (e as CustomEvent<EventDetail>).detail;
      if (!d?.suggestion_id || !d.message_id || !d.channelId) return;
      const s = fromEvent(d, d.channelId);
      setLive((prev) => [...prev.filter((x) => x.id !== s.id), s].slice(-50));
    }
    window.addEventListener(QA_SUGGESTION_EVENT, onSuggestion);
    return () => window.removeEventListener(QA_SUGGESTION_EVENT, onSuggestion);
  }, []);

  const byMessage = useMemo(() => {
    const map = new Map<string, QaSuggestionWire>();
    for (const s of [...(mine.data ?? []), ...live]) {
      if (s.channel_id === channelId && !hidden.has(s.id) && s.state === "DELIVERED" && !s.bot_message_id) {
        map.set(s.message_id, s);
      }
    }
    return map;
  }, [mine.data, live, hidden, channelId]);

  const hide = useCallback((suggestionId: string) => {
    setHidden((prev) => new Set(prev).add(suggestionId));
  }, []);

  return { byMessage, hide };
}
