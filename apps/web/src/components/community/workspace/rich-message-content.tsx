"use client";

import type { ReactNode } from "react";

import type { SampleContentBlock, SampleMessage } from "@/data/community/types";
import { splitMentions } from "@/lib/community/mentions";
import { cn } from "@/lib/utils";

/** How mention tokens resolve: member display names, and who "me" is. */
export type MentionContext = { nameOf: (userId: string) => string | undefined; meId?: string };

const NO_MENTIONS: MentionContext = { nameOf: () => undefined };

export function RichMessageContent({
  message,
  announcement,
  mentionContext = NO_MENTIONS,
  trailing,
}: {
  message: SampleMessage;
  announcement?: boolean;
  mentionContext?: MentionContext;
  /** Inline marker after the text (e.g. "edited"). */
  trailing?: ReactNode;
}) {
  if (message.blocks && message.blocks.length > 0) {
    return (
      <div
        className={cn(
          "mt-1.5 space-y-3 text-[15px] leading-7 text-glitch-text/95",
          announcement && "max-w-2xl",
        )}
      >
        {message.blocks.map((block, i) => (
          <Block key={i} block={block} ctx={mentionContext} />
        ))}
      </div>
    );
  }

  if (message.body.includes("```")) {
    return (
      <div className="text-[15px] leading-[1.45] text-glitch-text/90">{formatFenced(message.body, mentionContext)}</div>
    );
  }

  return (
    <div
      className={cn(
        "whitespace-pre-wrap break-words text-[15px] leading-[1.45] text-glitch-text/90",
        announcement && "text-base leading-7",
      )}
    >
      {formatInline(message.body, mentionContext)}
      {trailing}
    </div>
  );
}

function Block({ block, ctx }: { block: SampleContentBlock; ctx: MentionContext }) {
  if (block.type === "heading") {
    return (
      <h3 className="font-display text-xl font-semibold tracking-tight text-glitch-text sm:text-2xl">
        {block.text}
      </h3>
    );
  }
  if (block.type === "list") {
    return (
      <ul className="list-disc space-y-1.5 pl-5 text-glitch-text/90">
        {block.items.map((item) => (
          <li key={item}>{formatInline(item, ctx)}</li>
        ))}
      </ul>
    );
  }
  if (block.text.includes("```")) {
    return <div className="text-glitch-text/90">{formatFenced(block.text, ctx)}</div>;
  }
  return <p className="whitespace-pre-wrap text-glitch-text/90">{formatInline(block.text, ctx)}</p>;
}

/** Safe rich preview: no HTML injection. */
function formatFenced(body: string, ctx: MentionContext): ReactNode {
  const parts = body.split(/(```(?:\w+)?\n?[\s\S]*?```)/g);
  return (
    <div className="space-y-2 whitespace-pre-wrap">
      {parts.map((part, i) => {
        const m = part.match(/^```(?:\w+)?\n?([\s\S]*?)```$/);
        if (m) {
          return (
            <pre
              key={i}
              className="overflow-x-auto rounded-lg border border-glitch-border/60 bg-glitch-bg px-3 py-2 font-mono text-[13px] leading-5 text-glitch-text/85"
            >
              <code>{m[1]?.replace(/\n$/, "")}</code>
            </pre>
          );
        }
        return part ? <span key={i}>{formatInline(part, ctx)}</span> : null;
      })}
    </div>
  );
}

/** Mentions (`<@id>`, `<@&role>`, `@everyone`) become pills; the rest gets inline marks. */
function formatInline(text: string, ctx: MentionContext): ReactNode[] {
  return splitMentions(text).flatMap((seg, si): ReactNode[] => {
    if (seg.kind === "text") return formatMarks(seg.text, `t${si}`);
    if (seg.kind === "user") {
      const me = ctx.meId !== undefined && seg.id === ctx.meId.toLowerCase();
      return [
        <span
          key={`m${si}`}
          className={cn(
            "rounded-md px-1 py-px font-medium",
            me ? "bg-glitch-mention/20 text-glitch-mention" : "bg-glitch-accent/15 text-glitch-accent",
          )}
        >
          @{ctx.nameOf(seg.id) ?? "member"}
        </span>,
      ];
    }
    return [
      <span key={`m${si}`} className="rounded-md bg-glitch-mention/15 px-1 py-px font-medium text-glitch-mention">
        {seg.kind === "role" ? "@role" : seg.text}
      </span>,
    ];
  });
}

/** Inline marks inside plain text: **bold**, *em*, `code`, links. */
function formatMarks(text: string, prefix: string): ReactNode[] {
  const tokens = text.split(/(\*\*[^*]+\*\*|\*[^*]+\*|`[^`]+`|https?:\/\/[^\s<]+)/g);
  return tokens.map((token, j) => {
    const key = `${prefix}-${j}`;
    if (!token) return null;
    if (token.startsWith("**") && token.endsWith("**") && token.length > 4) {
      return (
        <strong key={key} className="font-semibold text-glitch-text">
          {token.slice(2, -2)}
        </strong>
      );
    }
    if (token.startsWith("*") && token.endsWith("*") && token.length > 2 && !token.startsWith("**")) {
      return (
        <em key={key} className="italic text-glitch-text/95">
          {token.slice(1, -1)}
        </em>
      );
    }
    if (token.startsWith("`") && token.endsWith("`") && token.length > 2) {
      return (
        <code key={key} className="rounded bg-glitch-surface-2 px-1 py-0.5 font-mono text-[0.85em] text-glitch-text/90">
          {token.slice(1, -1)}
        </code>
      );
    }
    if (/^https?:\/\//.test(token)) {
      return (
        <a
          key={key}
          href={token}
          target="_blank"
          rel="noopener noreferrer"
          className="text-glitch-accent underline decoration-glitch-accent/40 underline-offset-2 hover:decoration-glitch-accent"
        >
          {token}
        </a>
      );
    }
    return <span key={key}>{token}</span>;
  });
}
