import { registerOTel } from "@vercel/otel";

/**
 * OpenTelemetry for the BFF (GL-ADR-050): server spans for every request and
 * fetch spans whose `traceparent` reaches the Go services, so one trace runs
 * browser request → BFF → service → database. Off unless an OTLP endpoint is
 * set (`pnpm dev:up -- -WithObs`). Context goes only to our own services,
 * never to third parties (Cognito, Google).
 */
export function register() {
  if (!process.env.OTEL_EXPORTER_OTLP_ENDPOINT) return;
  registerOTel({
    serviceName: "web-bff",
    instrumentationConfig: {
      fetch: {
        propagateContextUrls: [/^https?:\/\/(127\.0\.0\.1|localhost|[a-z0-9-]+\.localhost)(:\d+)?\//],
        dontPropagateContextUrls: [/amazoncognito\.com|amazonaws\.com|googleapis\.com/],
      },
    },
  });
}
