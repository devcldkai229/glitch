"use client";

import type { ReactNode } from "react";

import type { SampleContentBlock, SampleMessage } from "@/data/community/types";
import { cn } from "@/lib/utils";

export function RichMessageContent({
  message,
  announcement,
}: {
  message: SampleMessage;
  announcement?: boolean;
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
          <Block key={i} block={block} mentions={message.mentions} />
        ))}
      </div>
    );
  }

  return (
    <div
      className={cn(
        "mt-0.5 whitespace-pre-wrap text-[15px] leading-relaxed text-glitch-text/90",
        announcement && "text-base leading-7",
      )}
    >
      {formatInline(message.body, message.mentions)}
    </div>
  );
}

function Block({
  block,
  mentions,
}: {
  block: SampleContentBlock;
  mentions?: string[];
}) {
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
          <li key={item}>{formatInline(item, mentions)}</li>
        ))}
      </ul>
    );
  }
  if (block.text.includes("```")) {
    return (
      <div className="text-glitch-text/90">{formatFenced(block.text, mentions)}</div>
    );
  }
  return (
    <p className="whitespace-pre-wrap text-glitch-text/90">
      {formatInline(block.text, mentions)}
    </p>
  );
}

/** Safe rich preview: no HTML injection. */
function formatFenced(body: string, mentions?: string[]): ReactNode {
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
        return part ? (
          <span key={i}>{formatInline(part, mentions)}</span>
        ) : null;
      })}
    </div>
  );
}

function formatInline(text: string, mentions?: string[]): ReactNode[] {
  const tokens = text.split(
    /(\*\*[^*]+\*\*|\*[^*]+\*|`[^`]+`|https?:\/\/[^\s<]+|@\w+)/g,
  );
  return tokens.map((token, i) => {
    if (!token) return null;
    if (token.startsWith("**") && token.endsWith("**") && token.length > 4) {
      return (
        <strong key={i} className="font-semibold text-glitch-text">
          {token.slice(2, -2)}
        </strong>
      );
    }
    if (
      token.startsWith("*") &&
      token.endsWith("*") &&
      token.length > 2 &&
      !token.startsWith("**")
    ) {
      return (
        <em key={i} className="italic text-glitch-text/95">
          {token.slice(1, -1)}
        </em>
      );
    }
    if (token.startsWith("`") && token.endsWith("`") && token.length > 2) {
      return (
        <code
          key={i}
          className="rounded bg-glitch-surface/80 px-1 py-0.5 font-mono text-[0.85em] text-glitch-accent"
        >
          {token.slice(1, -1)}
        </code>
      );
    }
    if (/^https?:\/\//.test(token)) {
      return (
        <a
          key={i}
          href={token}
          target="_blank"
          rel="noopener noreferrer"
          className="text-glitch-accent underline decoration-glitch-accent/40 underline-offset-2 hover:decoration-glitch-accent"
        >
          {token}
        </a>
      );
    }
    if (token.startsWith("@")) {
      const handle = token.slice(1);
      if (mentions?.includes(handle) || mentions?.length) {
        return (
          <span
            key={i}
            className="rounded px-0.5 font-medium text-glitch-accent"
          >
            {token}
          </span>
        );
      }
    }
    return <span key={i}>{token}</span>;
  });
}
