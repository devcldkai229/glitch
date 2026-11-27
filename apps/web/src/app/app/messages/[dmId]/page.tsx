"use client";

import { useParams } from "next/navigation";

import { DMConversation } from "@/components/social/dm-conversation";

export default function DirectMessagePage() {
  const { dmId } = useParams<{ dmId: string }>();
  return <DMConversation id={dmId} />;
}
