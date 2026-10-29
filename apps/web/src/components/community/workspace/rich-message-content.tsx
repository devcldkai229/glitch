"use client";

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
          "mt-2 space-y-3 text-[15px] leading-7 text-glitch-text/95",
          announcement && "max-w-2xl",
        )}
      >
        {message.blocks.map((block, i) => (
          <Block key={i} block={block} />
        ))}
      </div>
    );
  }

  return (
    <p
      className={cn(
        "mt-1 whitespace-pre-wrap text-[15px] leading-relaxed text-glitch-text/90",
        announcement && "text-base leading-7",
      )}
    >
      {renderMentions(message.body, message.mentions)}
    </p>
  );
}

function Block({ block }: { block: SampleContentBlock }) {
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
          <li key={item}>{item}</li>
        ))}
      </ul>
    );
  }
  return <p className="text-glitch-text/90">{block.text}</p>;
}

function renderMentions(body: string, mentions?: string[]) {
  if (!mentions?.length) return body;
  const parts = body.split(/(@\w+)/g);
  return parts.map((part, i) => {
    if (part.startsWith("@")) {
      const handle = part.slice(1);
      if (mentions.includes(handle)) {
        return (
          <span
            key={i}
            className="rounded px-0.5 font-medium text-glitch-accent"
          >
            {part}
          </span>
        );
      }
    }
    return <span key={i}>{part}</span>;
  });
}
