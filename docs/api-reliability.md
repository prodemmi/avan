# API reliability and message status

## Authentication and provider selection

Requests use `X-API-KEY` to authenticate to the workspace associated with that
key. Each send body must include `provider_id`, which selects an enabled
provider in that same workspace. Avan validates the payload for the selected
provider type and applies that provider's retry and fallback configuration.
Provider credentials remain configured in Avan and are never sent by clients.

Every send also requires an `Idempotency-Key` header (1–255 bytes). Keys are
unique within the workspace. Reuse a key only for a retry of the same logical
request; changing the provider, recipient, content, schedule, retry option, or
payload returns `409 Conflict`.

Example SMS request:

```http
POST /api/messages/send
X-API-KEY: <workspace API key>
Idempotency-Key: login-otp:challenge-123
Content-Type: application/json
```

```json
{"provider_id": 12, "recipient": "+98912000000", "text": "Message body", "quick_send": true, "retry": true}
```

Other channel payloads use the selected provider's fields:

```json
{"provider_id": 23, "recipient": "person@example.com", "title": "Subject", "description": "Email body"}
```

```json
{"provider_id": 34, "recipient_id": "123456789", "description": "Telegram message"}
```

Webhook providers accept `{"provider_id": 45, "description": "Webhook body"}`.

## Immediate and scheduled sends

`quick_send: true` sends before responding. Without it, the message is queued
for dispatch. A future RFC 3339 `schedule_at` stores the message as scheduled
and returns `202 Accepted` with its `message_id` and `scheduled_at`. The Redis
consumer checks for due messages as it polls the queue and enqueues them for
delivery. `schedule_at` must be in the future.

```json
{"provider_id": 34, "recipient_id": "123456789", "description": "Reminder", "schedule_at": "2026-12-08T09:00:00Z"}
```

Cancel a message by deleting its API message resource:

```http
DELETE /api/messages/123
X-API-KEY: <workspace API key>
```

Cancellation removes the row only while it is still scheduled for a future
time. A due, queued, sent, or failed message returns `409 Conflict`; an ID
outside the API key's workspace returns `404 Not Found`.

## Idempotent sends and response status

The first request creates one message row. Replays do not enqueue or invoke the
provider again. Responses include `message_id`, current `status`, and a
`duplicate` flag. Pending/scheduled requests return `202`, sent requests return
`200`, and failed requests return `502`. A replay of a failed request does not
retry delivery; submit a new logical request with a new key if a new send is
intended. Scheduled sends retain their original key and message through dispatch.

`GET /api/messages/{id}` returns status and delivery-attempt details only when
the message belongs to the API key's workspace. `sent` means the configured
notifier accepted the send operation, not that the recipient received or read
it.

## Workspace API security policy

In Dashboard → Settings, set the `api-security-policy` value to a JSON object:

```json
{"ip_allowlist":["192.0.2.0/24"],"api_key_allowlist":[12,15]}
```

Both fields are optional. IP entries accept IP addresses or CIDR prefixes;
`api_key_allowlist` contains IDs from the workspace's `api_keys` table. An
empty or absent policy preserves existing access. Invalid JSON, unknown fields,
invalid networks, or non-positive key IDs are rejected when configured and
fail closed on API requests.

The current server has no configured trusted-proxy list and explicitly ignores
forwarded client-IP headers for this policy. Allowlisting therefore uses the
direct network peer address. Deployments behind a proxy must establish an
explicit trusted-proxy policy before using forwarded client IPs.

## Provider callbacks

The current SMS, email, Telegram, Slack, and webhook integrations do not expose
an inbound delivery/read callback route or persist provider delivery receipts.
Consequently `delivered` and `read` are intentionally not reported. Those
states can be added when a provider callback with verifiable message
correlation is integrated.
