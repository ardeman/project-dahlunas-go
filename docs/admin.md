# Admin dashboard

`/admin` is a private area for Ardeman (and later other allowlisted Google
accounts) to inspect stuck orders and reset Bedug activation moves. Buyers never
see it; pages send `noindex`.

## Setup

All three variables are required together; if any is set, the others must be
valid or the server refuses to start. Leave all three unset to disable `/admin`.
The routes also need `SHOP_ENABLED=true` (orders live in Firestore through the
shop service).

1. Create a Google Cloud OAuth 2.0 **Web client** ID (or reuse one). Authorized
   JavaScript origins must include the shop origin (for example
   `https://dahlunas.ardeman.com` and `http://localhost:8080` for local runs).
2. Set `GOOGLE_OAUTH_CLIENT_ID` to that client ID (public).
3. Set `DAHLUNAS_ADMIN_EMAILS` to a comma-separated list of Google account
   emails that may sign in (lowercase). Add further admins later by extending
   the list and redeploying.
4. Set `DAHLUNAS_ADMIN_SESSION_KEY` to at least 32 bytes of hex
   (`openssl rand -hex 32`). Store it in Secret Manager on Cloud Run.

## Sign-in

Open `/admin/login`, choose Google, and complete the GIS prompt. Dahlunas
verifies the ID token (audience, issuer, expiry, verified email) against the
allowlist, then sets an HttpOnly `__session` cookie whose value starts with
`adm.` (HMAC-signed, 12-hour life). Removing an email from the allowlist revokes
access on the next request.

Checkout CSRF also uses `__session`, but only as 64 hex characters. An admin
session is never accepted as a CSRF token. Opening the shop while signed in to
admin may replace the cookie with a new CSRF value; sign in again at `/admin`
afterwards.

## Pages

- `/admin` — counts for the delivery-pending and awaiting-payment queues (same
  flags as the delivery sweep), a filter across those rows, order-id lookup
  (32 hex).
- `/admin/orders` — order history, newest first, with filters for creation date
  (WIB), payment status, and project. Each page shows up to 25 orders.
- `/admin/activations` — Bedug activation move reset.
- `/admin/orders/{id}` — status, what happens next, a short timeline, and copy
  buttons for the id, buyer email, and code when one was minted.

History reads the existing order payloads, including legacy orders, and filters
them in memory. Each history request scans the collection, so use indexed fields
if order volume grows. Email search across all orders is not available.

## Activation reset

`POST /admin/activations/reset` with `code_id` (32 lowercase hex, the activation
document id) sets `Moves` to 0 so the buyer can move the code again. The current
device binding is unchanged. See [activation](activation.md).
