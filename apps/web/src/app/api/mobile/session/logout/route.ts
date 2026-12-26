import { endIdentitySession } from "@/lib/bff/end-session";
import { noStoreJson, readMobileSession } from "@/lib/bff/mobile-session-server";

/**
 * Mobile sign-out: marks the device signed out at Identity and revokes the
 * refresh family (best effort). Always 200; the app deletes its stored
 * session whatever the outcome.
 */
export async function POST(req: Request) {
  const current = await readMobileSession(req);
  await endIdentitySession(current?.token ?? null);
  return noStoreJson({ ok: true });
}
