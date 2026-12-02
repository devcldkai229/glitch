# Slack webhook files (GL-ADR-061)

Alertmanager reads one Slack Incoming Webhook URL per receiver from
`secrets/` (gitignored, mounted read-only). Each file holds one line in the
shape of `slack_webhook_url.example`:

| File | Slack channel |
|---|---|
| `secrets/slack_alert-critical` | #alert-critical (copy of every P0/P1) |
| `secrets/slack_alerts-payment` | #alerts-payment |
| `secrets/slack_alerts-security` | #alerts-security |
| `secrets/slack_alerts-infrastructure` | #alerts-infrastructure |
| `secrets/slack_alerts-services` | #alerts-services |
| `secrets/slack_alert-media` | #alert-media |

Several files may hold the same URL until each channel has its own webhook
(the message title names the target channel). After changing a file:
`curl -X POST http://127.0.0.1:9097/-/reload`. `tools/obs-watchdog.py` posts
to `slack_alert-critical` directly when the alerting pipeline itself is down.
Never commit, paste or log these URLs.
