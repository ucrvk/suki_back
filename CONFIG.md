# Configuration

This project supports command-line flags and environment variables.

## Preferred environment variables

Use the `MAIDPIC_` prefix for all deployment settings:

- `MAIDPIC_SUPABASE_URL`
- `MAIDPIC_SUPABASE_API_KEY`
- `MAIDPIC_OUTPUT_DIR`
- `MAIDPIC_DB_PATH`
- `MAIDPIC_LISTEN_ADDR`
- `MAIDPIC_QUALITY`
- `MAIDPIC_SPEED`
- `MAIDPIC_UPDATE_NOW`
- `MAIDPIC_CHROME_WEBP`

## Legacy compatibility

For backward compatibility, the app also accepts:

- `SUPABASE_URL`
- `SUPABASE_API_KEY`

## Flag mapping

- `-url` -> Supabase URL
- `-apikey` -> Supabase anon/public key
- `-out` -> output directory
- `-db` -> SQLite database path
- `-listen` -> Gin listen address
- `-quality` -> AVIF quality
- `-speed` -> AVIF speed
- `-u` -> run one maid image sync on startup
- `-chrome-webp` -> serve WebP to Chromium browsers while keeping `.avif` URLs

## Chromium WebP compatibility (temporary)

When `MAIDPIC_CHROME_WEBP=1` (or `-chrome-webp`) is enabled, image responses to
Chrome/Edge/Opera User-Agents are served as lazily generated WebP with
`Content-Type: image/webp`, while the URL and on-disk `.avif` source stay
unchanged. Firefox and non-browser clients keep receiving AVIF. All image
responses include `Vary: User-Agent`. WebP variants are cached next to the AVIF
source with a `.webp` suffix and regenerated when the AVIF source is newer.

## Suggested defaults

- `MAIDPIC_SUPABASE_URL=https://uzlzkjuijruqanetagxh.supabase.co`
- `MAIDPIC_SUPABASE_API_KEY=...`
- `MAIDPIC_DB_PATH=./data/maid_pic.db`
- `MAIDPIC_OUTPUT_DIR=./data/pic`
- `MAIDPIC_LISTEN_ADDR=:6988`

## Server-side notifications

Business events are independent of the delivery provider. `Config.NotificationSender`
accepts an implementation of `NotificationSender.Send(context.Context, Notification)`.
The notification carries an event type and either a user ID or a topic, plus its title,
body and event data. The sender resolves channel credentials and topic subscriptions.
Senders must honor context cancellation; delivery has a 10-second deadline.

The retained events are `booking_open`, `booking_success`, `booking_token_invalid`
and `session_refresh_invalid`. Individual session preferences remain in
`notification_enabled`; personal notifications are disabled by default. Failed
notification delivery does not fail a successful booking or prevent requeueing.

No sender is configured by default: events are skipped with a log entry, not sent or
queued for retry. ServerChan is planned but is not implemented or enabled yet.
No device notification permission, device token or Firebase credential is required.

## Database initialization

Startup creates missing tables and indexes using the current schema. Database
replacement is managed separately; the application does not migrate, rebuild or
copy data from older schemas. Use a new database or prepare the current schema
before starting this version.
