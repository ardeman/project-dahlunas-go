# Dahlunas

One checkout for all of Ardeman's own projects. A buyer picks a product in Dahlunas's own shop and pays there through a payment gateway (Midtrans first), the gateway's webhook tells Dahlunas, and Dahlunas sends back what was bought: for offline apps such as Coba Lagi, a signed unlock code the app checks without going online.

Go (standard library first) with htmx pages, running on Cloud Run behind Firebase Hosting.

## Setup

- Go 1.24 or newer.
- `gcloud` (Google Cloud SDK) to deploy; Docker isn't needed, since Cloud Run builds from source.
- Firebase CLI (`npm i -g firebase-tools`) for the Hosting rewrite. `.firebaserc` already selects project `dah-lunas` and its two Hosting sites.
- For local configuration, use the single `.env.example` template:

  ```sh
  cp -n .env.example .env.development
  cp -n .env.example .env.production
  ```

  Fill each local file with the matching Midtrans credentials. Keep `MIDTRANS_PRODUCTION=false` in `.env.development`; set it to `true` in `.env.production`. Use separate signing keys for sandbox codes and production codes. Both local files are ignored by Git and excluded from build uploads. On Cloud Run, configure secrets through Secret Manager.
  Keep `SHOP_PRODUCTION` equal to `MIDTRANS_PRODUCTION` in each file. Both environments use project `dah-lunas`, with separate order collections and Cloud Run services. The example includes the verified sender `receipts@dahlunas.ardeman.com`; both environments share one sending-only Resend key, secret `resend-api-key-development`. Production needs its actual public HTTPS base URL. Leave checkout disabled until setup is complete.
- Select an environment with one of the commands below. Each runs in a subshell, so switching does not leave credentials in your current shell. The server does not load environment files automatically. You can also copy the template to `.env` and load it using the same command pattern.
- GitHub Actions signs in to Google Cloud through Workload Identity Federation (pool `github`, provider `dahlunas-repo`, accepting only this repository's `main` branch) as `dahlunas-deployer`, which may deploy from source and act as the two runtime accounts; no key is stored in GitHub. The repository's `production` environment lists the owner as required reviewer.
- Production uses real money, including test purchases. Checkout is disabled by default (`SHOP_ENABLED=false`). Follow [checkout setup](docs/checkout.md) for Midtrans, Firestore, Resend, signing keys and refund terms before enabling it.

## Commands

| What | Command |
| --- | --- |
| Run locally | `go run ./cmd/server` (http://localhost:8080) |
| Run with development configuration (sandbox payments) | `(set -a; source .env.development && go run ./cmd/server)` |
| Run with production configuration | `(set -a; source .env.production && go run ./cmd/server)` |
| Test | `go test ./...` |
| Checks | `test -z "$(gofmt -l .)" && go vet ./... && go test ./...` |
| Make a signing key | `go run ./cmd/mint new-key -project 1 -key 1` (writes the seed to a `.key` file, prints the public key) |
| Mint a code by hand | `go run ./cmd/mint code -project 1 -product 1 -key 1` (reads `DAHLUNAS_KEY_1_1`) |
| Deploy the services | Automatic: a push to `main` that passes the checks deploys `dahlunas-development`, then `dahlunas` after the owner approves the `production` environment in GitHub Actions; a newer push cancels an approval still waiting |
| Deploy the service by hand | `gcloud run deploy dahlunas --source . --region asia-southeast2` |
| Deploy Hosting | `firebase deploy --only hosting` (both sites), or `--only hosting:sandbox` / `hosting:production` |

## Test a payment

Use the sandbox, https://dah-lunas-sandbox.web.app (service `dahlunas-development`). Its payments are Midtrans test payments with no real money; every purchase on `dahlunas.ardeman.com` is real.

1. Open a project page, for example https://dah-lunas-sandbox.web.app/projects/coba-lagi, choose an amount, enter an email you can read, accept the terms and press **Continue to payment**.
2. On the order page, Midtrans Snap is embedded and opens at once. Choose a method (QRIS when Midtrans has activated it); a QR code stays valid for 15 minutes.
3. Right-click the QR code and copy the image address, for example `https://merchants-app.sbx.midtrans.com/v4/qris/gopay/<ref>/qr-code`. If the simulator calls it unparsable, use `https://api.sandbox.midtrans.com/v2/gopay/<ref>/qr-code` with the same `<ref>`.
4. Open Midtrans's [QRIS simulator](https://simulator.sandbox.midtrans.com/v2/qris/index), paste the address, press **Scan QR**, check the amount and press **Pay**.
5. Within seconds Snap says "Payment successful" and the order page shows the LUNAS stamp and the code; press **Check status** in Snap if it hasn't updated. The email with the code arrives shortly after.

If the order page stays on "Waiting for payment", check the Midtrans notification reached the service in the `dahlunas-development` logs (`/webhooks/midtrans`) and look at the order in Firestore under `orders-sandbox/<order id>`. The dashboard's "Test notification URL" button gets a 401 by design: its samples aren't signed with the merchant key. Last passed end to end on 2026-10-29.

## Layout

- `cmd/server/` starts the HTTP server (`PORT`, set by Cloud Run).
- `cmd/mint/` makes signing keys and unlock codes by hand.
- `internal/unlock/` makes and checks unlock codes ([format](docs/code-format.md)) and reads signing keys: `DAHLUNAS_KEY_<project>_<key id>` holds the key's 32-byte Ed25519 seed in hex.
- `internal/web/` holds routes, page templates (`templates/`) and static files (`static/`, htmx vendored at 2.0.4).
- `internal/app/` validates environment configuration and assembles the service.
- `internal/shop/` owns the validated project catalog, orders, fulfillment and delivery leases; its embedded default is `catalog/coba-lagi.json` ([project configuration](docs/projects.md)).
- `config/` holds per-environment catalogs with more projects, copied into the image at `/config` and chosen by `SHOP_CATALOG_FILE`.
- `internal/payment/` defines the gateway interface; `internal/midtrans/` implements Snap and verified notifications, and `internal/zeny/` implements optional hosted payment links and signed notifications beside Midtrans ([setup](docs/zeny.md)).
- `internal/orderstore/` persists orders in Firestore with conditional writes; `internal/delivery/` sends purchase emails in the buyer's language through Resend.
- `public/` is Firebase Hosting's folder. `firebase.json` has two sites in `asia-southeast2` (Jakarta): target `production` (site `dah-lunas`, custom domain `dahlunas.ardeman.com`) rewrites every request to the Cloud Run service `dahlunas`, and target `sandbox` (site `dah-lunas-sandbox`, https://dah-lunas-sandbox.web.app) to `dahlunas-development`.
- `.github/workflows/deploy.yml` runs on pushes to `main` that change the service: it runs the Checks command, then deploys both Cloud Run services. `.github/workflows/checks.yml` runs the Checks command alone on pull requests and on pushes to `main` that change docs, Markdown, `public/`, `firebase.json` or CI files, so the Actions list shows by workflow name which runs deployed. A push that changes both still starts Checks, but it skips the checks there, since Deploy runs them.
- `docs/code-format.md` specifies the shared offline unlock-code format for Dahlunas and the apps.
- `docs/activation.md` specifies `POST /activations`, which binds a code to one device for projects that opt in (Bedug), and the signed activation the app keeps.
- `docs/admin.md` describes the optional `/admin` dashboard (Google sign-in, order queues, transaction history with date, status and project filters, and Bedug activation reset).

The server serves a bilingual shop at `/`, policies at `/terms`, `/refunds` and `/privacy`, private order pages at `/orders/{id}/{token}`, Midtrans notifications at `/webhooks/midtrans`, optional Zeny notifications at `/webhooks/zeny`, the scheduled delivery sweep at `/tasks/deliveries` (only with `DAHLUNAS_TASK_TOKEN`), an optional owner admin area at `/admin` (Google allowlist sign-in; [setup](docs/admin.md)), and a health check at `/health`. With checkout disabled, the pages still list the catalog's products and rupiah prices, with the checkout form disabled and labelled as opening soon. Pages show one language at a time: `?lang=id` or `?lang=en` picks it (links keep the choice), otherwise the browser's `Accept-Language`, otherwise Indonesian.

## Roadmap

1. **Code format:** [version 1](docs/code-format.md) carries project, product, id and date, signed with Ed25519, in 148 characters for copy/paste or QR scanning. `internal/unlock` makes and checks it, tested against the documented fixture.
2. **Minting:** `cmd/mint` makes a project's signing key (the seed goes to a file for Secret Manager, never to the screen) and codes by hand, for orders before the webhook exists.
3. **Shop and Midtrans:** implemented for Coba Lagi with three rupiah support amounts, Snap embedded on the order page, QRIS, policy pages, Firestore orders, signature/status verification, idempotent unlock codes and Resend email. [Setup and operation](docs/checkout.md). An end-to-end sandbox payment (QRIS → notification → code → email) passed on 2026-10-26 on the `dahlunas-development` Cloud Run service. The production service `dahlunas` runs at `dahlunas.ardeman.com` since 2026-10-26 with refund terms, Turnstile, email and alerts configured. Midtrans approved the individual account ("Registrasi perorangan") on 2026-11-16; production Midtrans keys are in Secret Manager, `SHOP_ENABLED=true`, the payment notification URL is `https://dahlunas.ardeman.com/webhooks/midtrans`, and the production delivery Scheduler job is resumed. Snap token creation works with production keys; Midtrans still showed "No payment channels available" in Snap while "GoPay Dynamic QRIS" activation was processing (MAP lists GoPay/VA/card as active). Checkout no longer filters `enabled_payments`, so Snap will show channels as Midtrans turns them on. Coba Lagi bundles the production public key (key id 2) and describes buying in its privacy policy; its debug builds can take sandbox codes for testing. Remaining: once Snap lists a channel, one real Rp 5.000 payment end to end, then a "Buy a code" link to `https://dahlunas.ardeman.com/projects/coba-lagi` on Coba Lagi's website and donation sheet (parent area, GitHub builds only), work done in the Coba Lagi repo. On 2026-10-29 Midtrans asked for rupiah prices on the site and proof of a working transaction flow before activating payment methods. On 2026-11-04 Midtrans asked for a licence to resell the codes; the answer is a signed statement that they are license codes for Ardeman's own apps, with proof of authorship, and the footer and terms now say so. Other payment methods and their minimum-price thresholds remain future work.
4. **Projects:** implemented through a validated JSON catalog with per-project products, prices, signing key IDs, and Indonesian/English email wording. Orders retain their original delivery copy. [Configuration and rotation](docs/projects.md). More of Ardeman's own side projects can join through the catalog; today every product delivers a signed unlock code, so a project that needs another kind of delivery (such as turning on a web account or calling its own server) adds that delivery when it arrives.
   - **Bedug** (project 2): infaq codes for its Windows and Linux builds, at Coba Lagi's three amounts. Sandbox (`config/catalog-sandbox.json`, key 1, public key `31267471750b709622d73dbf2dc88df415d67895609910fa967a0545b04f7e50`) live on `dahlunas-development` since 2026-10-26. Production (`config/catalog-production.json`, key 2, public key `820275c082708b4be3887c0a51e468712c4f3fdc040d5124b5580a4d7d340b87`) sells the same three amounts with device activation. Each code is active on one device and moves to another up to 3 times ([device activation](docs/activation.md)). Bedug's direct builds redeem codes under Settings → Infaq; release builds ship the production public key.
   - **Catat Saja** (project 3): prepaid Plus (1 / 3 / 12 months) written to the buyer's account via `delivery: account` in the catalog. Checkout needs a short-lived token from Catat Saja; after Midtrans payment, Dahlunas POSTs to Catat Saja's `deliverPlus` Function. Both catalogs include it and need `SHOP_CATALOG_FILE`, `CATATSAJA_DELIVER_URL`, `DAHLUNAS_DELIVERY_SECRET` and `PLUS_CHECKOUT_SECRET`; Catat Saja shares its secrets with production only, so a free sandbox payment never grants real Plus. Midtrans recurring Plus remains later.

5. **Worldwide:** Zeny is live as the optional second gateway beside Midtrans: hosted payment links in rupiah, verified `payment.paid` notifications, and idempotent code delivery. Sandbox end-to-end and Zeny's go-live checklist (including signature check) passed on 2026-12-13; production uses Live keys and `https://dahlunas.ardeman.com/webhooks/zeny`, with `CHECKOUT_AB_ZENY_PERCENT=50` so new checkouts default to Zeny half the time (buyers can still pick Midtrans). [Setup](docs/zeny.md). Xendit can join once there is a company (it accepts only legal entities).
6. **Ready for a rush** (traffic stays small, since apps check codes offline; these are what break first):
   - Resend domain `dahlunas.ardeman.com` is verified (sandbox delivery passed on 2026-10-26); monitor delivery. Codes are also shown on the paid page.
   - Checkout has a per-instance rate limit and server-verified Turnstile protection, configured in production. Fleet-wide edge limits remain future work.
   - [Daily sales email](docs/checkout.md#daily-sales-email) requires a production Scheduler job at 08:00 WIB. Each allowlisted admin receives a separate email only for days with confirmed payments.
   - Delivery retries: a scheduled sweep resends stuck emails and logs orders needing review ([delivery monitoring](docs/checkout.md#delivery-monitoring)); its Cloud Scheduler job and log alerts run on `dahlunas-development` since 2026-10-26 and on production since 2026-11-16 (job resumed when sales opened). One code per payment is enforced by conditional writes and a fixed code ID. The same sweep asks Midtrans about unpaid orders whose notification never arrived and fulfils those found paid; Zeny orders use the stored payment-link id when present.
   - Card fraud and chargebacks: keep amounts small; codes checked offline can't be taken back.
   - Midtrans may ask for more documents as volume grows; taxes (NPWP; VAT abroad unless a merchant of record handles it).

## License

Dahlunas is licensed under the [MIT License](LICENSE). The vendored [htmx 2.0.4](https://github.com/bigskysoftware/htmx/tree/v2.0.4) script uses the [Zero-Clause BSD license](internal/web/static/htmx.LICENSE).
