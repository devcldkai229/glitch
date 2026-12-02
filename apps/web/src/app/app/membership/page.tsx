import { redirect } from "next/navigation";

/** Plans & billing live on the personal page. */
export default function MembershipIndexPage() {
  redirect("/app/membership/personal");
}
