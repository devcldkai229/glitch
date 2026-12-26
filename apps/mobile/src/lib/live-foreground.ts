/**
 * Android foreground service for a phone live (camera + microphone). Without
 * it Android stops the camera when GLITCH leaves the screen. Missing in a
 * build made before this module existed: then start/stop do nothing.
 */
import { requireOptionalNativeModule } from "expo";

type Native = { start(title: string, text: string): void; stop(): void };
const native = requireOptionalNativeModule<Native>("LiveForeground");

export const liveForegroundAvailable = native != null;

export function startLiveForeground(title: string, text: string): boolean {
  try {
    native?.start(title, text);
    return native != null;
  } catch {
    return false;
  }
}

export function stopLiveForeground(): void {
  try {
    native?.stop();
  } catch {
    // Already stopped.
  }
}
