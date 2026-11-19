import { redirect } from "next/navigation";

/** Plans & billing live on the personal page; the old preview studio is gone from navigation. */
export default function MembershipIndexPage() {
  redirect("/app/membership/personal");
}
