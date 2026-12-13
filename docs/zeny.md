# Zeny checkout

Zeny is the optional second gateway beside Midtrans for Ardeman's own projects.
Buyers still pick products priced in rupiah in the catalog; at checkout they may
choose Midtrans (Snap, QRIS and other Indonesian methods) or Zeny (a hosted
payment link with local methods and international cards). Catalog entries stay
`midtrans` / `IDR`; Zeny is selected on the checkout form, not in the catalog.

## Setup

1. Create a Zeny merchant account and note the API secret key, API base URL
   (HTTPS origin only, for example `https://api.zeny.io`), and webhook signing
   secret for this environment.
2. Select the environment with `SHOP_PRODUCTION=false` for tests and `true` for
   real payments. The original `MIDTRANS_PRODUCTION` setting remains supported;
   when both are set, they must agree. This single mode controls both gateways,
   HTTPS requirements, and the existing sandbox/production Firestore collections.
3. Set `ZENY_API_SECRET_KEY`, `ZENY_API_BASE_URL`, and `ZENY_WEBHOOK_SECRET`
   privately (Secret Manager on Cloud Run). Midtrans keys remain required for
   the default checkout path. All three Zeny variables are required whenever
   `ZENY_API_SECRET_KEY` is set, even if you only sell through Midtrans for now.
4. Optional `CHECKOUT_AB_ZENY_PERCENT` (0–100) sets how often new checkouts
   default to Zeny when both gateways are configured; if unset, the default is
   50. Buyers can always override the dropdown before paying.
5. Register the webhook URL `https://<host>/webhooks/zeny` for `payment.paid`
   (and use Zeny's test/signature-check events to verify delivery). Dahlunas
   verifies `Webhook-Timestamp` and `Webhook-Signature` on every notification.

## Behaviour

- Checkout creates a one-payment Zeny payment link per order. The link ID (`pl_…`)
  is stored on the order as `ProviderID` and used for status checks and cancel.
- Amounts are whole rupiah sent to Zeny as decimal strings (`19000.00` IDR).
- Buyers on Zeny orders open the hosted URL from the order page; Midtrans orders
  still use embedded Snap.
- Unpaid orders can switch between Midtrans and Zeny from the order page when
  both gateways are configured; Midtrans method changes still cancel through
  Midtrans first. Cards are never cancelled on Midtrans method changes.
- The delivery sweep calls Zeny's payment-link API when `ProviderID` is set, and
  Midtrans's status API by order ID otherwise.

## Sandbox test

1. With Zeny and Midtrans configured in development, open a project page on the
   sandbox Hosting site, choose Zeny in the payment dropdown, and complete the
   form.
2. On the order page, follow **Pay with Zeny** and complete a test payment in
   Zeny's UI.
3. Confirm the order page shows **LUNAS** and the unlock code, and that
   `/webhooks/zeny` logged a verified `payment.paid` on the Cloud Run service.

## Production

Production uses the Live API base (`https://api.usezeny.com`), Live secret key,
and a Production webhook endpoint at `https://dahlunas.ardeman.com/webhooks/zeny`
for `payment.paid`. Sandbox and Production each have their own `whsec_…`.
Zeny's go-live checklist was completed on 2026-12-13 (Live key, Production
endpoint, sandbox test event `2xx`, and signature check `401` / Passed).
`CHECKOUT_AB_ZENY_PERCENT` controls how often the shop defaults to Zeny.
