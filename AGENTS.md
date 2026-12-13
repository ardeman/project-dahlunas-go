# AGENTS.md

Instructions for AI coding agents working in this repo. Read `README.md` for the overview, setup, commands and layout. This file does not repeat them.

## Definition of done

A change is done only when the **Checks** command in `README.md` passes. If you can't run it, say so; don't claim it passed. Add or update tests for any behavior you change.

## Conventions

- Prefer hyphens (`-`) in folder names; use underscores (`_`) when hyphens aren't allowed. Go package folders use short lowercase names without separators.
- Use Conventional Commit subjects (`feat:`, `fix:`, `docs:`, `chore:` …).
- Follow Effective Go; `gofmt` and `go vet` must be clean. Prefer the standard library; a new module needs a reason recorded under "Decisions".
- Packages live under `internal/`; `cmd/` holds only small `main` packages.
- Pages are server-rendered `html/template` with htmx for interaction; no JavaScript build step. User-facing text comes in Indonesian and English.
- Each gateway sits behind one Go interface, so projects never depend on a gateway directly.

## Guardrails

- **Own projects only.** Dahlunas takes payments for Ardeman's own projects. Collecting money for other businesses needs a Bank Indonesia payment licence (PJP); don't add that without the user deciding it.
- **Secrets:** gateway keys, webhook tokens and signing private keys come from environment variables (Secret Manager on Cloud Run). Never commit them, print them or write them into logs.
- **Webhooks:** check every webhook's token or signature before acting, and make handling idempotent: the same payment never sends two codes.
- **Buyer data:** keep only what delivery needs (email, order id, product). Each project's privacy policy must say Dahlunas handles it.
- **Children's apps:** apps such as Coba Lagi never call Dahlunas. They only check codes offline; the checkout is reached from the project's website.

## Keeping docs current

- When you change a command, the layout or the setup, update `README.md`. When you change a convention or rule, update this file.
- `CLAUDE.md` and `GEMINI.md` must contain only the import of this file, and `.github/copilot-instructions.md` only a pointer to it.

## Decisions

Record architectural choices here as one line each: date, decision, reason.

- 2026-12-13: Admin transaction history reads existing Firestore order payloads and filters in memory so older orders appear without a migration; add indexed fields when collection scans become too costly.

- 2026-11-24: Purchase emails use one language, the shop language at checkout, stored on the order so a retry sends the same body; older orders without it stay bilingual.

- 2026-11-24: The order stores the payment type Midtrans reports, since Snap reports no method choice to the page, which then offers "Change payment method", which cancels at Midtrans, confirms the authoritative status, and only then opens a replacement order (Midtrans never accepts a used order ID again). A payment that wins the race is kept. Cards are excluded, because cancelling could void a charge being captured. Snap reports no height either, so payment covers the screen instead of sitting in a frame that either leaves a gap or scrolls inside the page.

- 2026-11-24: A submitted checkout form makes at most one usable order: its order ID is a hash of the form's CSRF value and inputs, checked before Turnstile since its tokens work once. A recent order is offered again from the browser's own storage (24 hours), never looked up by email, which would reveal other people's purchases. Buying again stays possible: Plus months add up and codes can be bought for others.

- 2026-11-09: The shop has an `/about` business profile (owner Ardeman as an individual, Jakarta, contact, products, how buying works) linked from every footer, and projects carry optional `about` paragraphs and a `website`; Midtrans's review asked for a business profile and complete product descriptions on the site.
- 2026-10-29: With checkout off, the shop still shows the catalog with rupiah prices and a disabled form ("Pembayaran segera dibuka"), not just a closed notice; Midtrans's review needs prices on the registered site, and its live keys come only after approval.
- 2026-10-26: CI is two workflows, Deploy for pushes to `main` that change the service (running the checks through a reusable call first) and Checks for pull requests and docs or CI pushes, chosen by GitHub's path filters; a run's name is fixed before any job runs, so one workflow couldn't show in the Actions list whether it deployed. A push changing both kinds also starts Checks, whose first job compares the pushed files and skips the checks, so they run once.

- 2026-10-26: Bedug codes are bound to one device: the app activates a code through `POST /activations` with a random install ID (never a hardware ID), Dahlunas keeps a per-code record with the install ID's hash and signs an activation the app checks offline. Entering the code elsewhere moves it, at most 3 times (then support resets it); the weekly check never moves it. Bedug goes online, while children's apps stay offline-only, so activation is a per-project catalog opt-in. Contract: `docs/activation.md`.

- 2026-10-26: Bedug joins as project 2, selling infaq codes only to its Windows and Linux builds, where store billing doesn't exist; its phone and Mac App Store builds keep in-app purchase, as store rules require. More projects come through per-environment catalogs in `config/`, copied into the image, since sandbox and production sign with different key IDs; production keeps the embedded Coba Lagi catalog until an app can accept a new project's codes. Catat Saja Plus will be a real subscription written to the buyer's account, not a code (planned, README → Roadmap).

- 2026-11-16: Bedug's direct builds accept sandbox codes (Settings → Infaq); production still waits on a Bedug signing key and catalog entry. Catat Saja already ships Plus finance features behind a hand-set plan; Dahlunas subscription checkout and account delivery start after its paid-test step (README → Roadmap).
- 2026-12-03: Bedug production sells infaq codes (catalog key id 2, `DAHLUNAS_KEY_2_2`); the soon stub is removed and release Bedug builds ship public key `820275c082708b4be3887c0a51e468712c4f3fdc040d5124b5580a4d7d340b87`.

- 2026-10-26: The home page lists projects as cards (icon, name, tagline, lowest price) linking to `/projects/<slug>`, where the checkout form offers price tiers as amount boxes; with one project the home page is that project's page. Project websites link to the project's page, which stays put as projects join.

- 2026-10-26: The home page groups products by project, with an optional catalog name, icon and per-language screenshot served from `internal/web/static/products/`; file names only, never URLs, so no third-party image request exposes buyer IPs. Rupiah prices group thousands with dots (`Rp 19.000`).

- 2026-10-26: The sandbox gets its own Hosting site, `dah-lunas-sandbox.web.app`, rewriting to `dahlunas-development` in the same Firebase project; a memorable address, and sandbox tests now pass through Hosting like production. The checkout CSRF cookie is named `__session`, the only cookie Hosting forwards. Separate Firebase projects per environment can wait until others get dev access.

- 2026-10-26: Pages show one language at a time, chosen by `?lang=` carried on internal links, else `Accept-Language`, else Indonesian; Firebase Hosting forwards no cookie but `__session` to Cloud Run, so a language cookie would never arrive.

- 2026-10-26: GitHub Actions deploys both Cloud Run services after the checks pass on `main`, development automatically and production after the owner's approval in a GitHub environment, signing in through Workload Identity Federation as a narrow deployer account; a manual deploy was forgotten once, and no long-lived Google key may sit in GitHub. Pushes that change only docs, Hosting or CI files skip both deploys. The approval is its own job, which a newer push cancels while it waits, so only the latest build is offered; the deploy job after it never cancels. Firebase Hosting stays a manual deploy, since its rewrite rarely changes.

- 2026-10-26: Pages look like an Indonesian shopping receipt (struk belanja): white paper, true black, one stamp red, self-hosted Archivo (OFL, no third-party font requests that would expose buyer IPs), dashed rules between line items (home projects, amount choices, order details, terms prices), and a single "LUNAS" stamp as the memorable element; avoids generic generated-site tells (gradient washes, shadowed rounded cards, uppercase eyebrows). Not a thermal strip on a desk.

- 2026-12-13: Shop UI polish keeps the struk belanja direction: denser type, paper column on a cool desk grey, home and checkout amounts as line items instead of bordered cards or price boxes; header and footer use serrated cut edges, all other separators use dashed rules; screenshots stay on project pages only.

- 2026-10-26: Email delivery is retried by a Cloud Scheduler call to a bearer-token endpoint that queries a top-level `deliveryPending` Firestore field, with fixed log lines for log-based alerts; Cloud Run has no background worker, and gateway notifications alone may stop before a stuck email is sent.

- 2026-10-26: The delivery sweep also reconciles unpaid orders through an optional gateway `Checker` (Midtrans status API; Zeny payment-link GET), queried by a top-level `awaitingPayment` field after 10 minutes and abandoned after 48 hours; a lost notification must not leave a paid order unfulfilled.

- 2026-10-26: Checkout uses a bounded per-instance token bucket (burst 10, refill 30/minute) plus server-verified Turnstile required in production; avoids retaining buyer IPs or trusting proxy headers, while leaving payment webhooks unaffected. Fleet-wide edge quotas remain separate.

- 2026-12-13: Zeny replaces Lemon Squeezy for hosted checkout: optional payment links beside Midtrans, A/B default via `CHECKOUT_AB_ZENY_PERCENT` with a buyer dropdown (including switch from an open Midtrans payment), signed `payment.paid` webhooks, and IDR amounts as decimal strings; one shared production flag; catalog stays Midtrans/IDR.
- 2026-12-13: Owner admin at `/admin` uses Google Identity Services plus an email allowlist (`DAHLUNAS_ADMIN_EMAILS`) and a signed `adm.…` `__session` cookie (Hosting only forwards that name; checkout CSRF stays 64 hex and rejects admin sessions); queues reuse Firestore delivery/payment flags; Bedug move resets go through the dashboard instead of hand-editing Firestore.

- 2026-10-26: Owned projects use a validated JSON catalog with per-project signing key IDs and bilingual delivery copy; each order snapshots its product and wording so configuration changes cannot alter pending fulfillment. Secrets remain in environment variables.

- 2026-10-26: Checkout uses Firestore Native mode with conditional REST writes and separate sandbox/production collections, so Cloud Run instances share durable orders without a database driver dependency. Resend delivers codes behind a mail interface, using a durable lease and provider idempotency keys; automatic retries stop after 23 hours, before Resend's 24-hour deduplication window expires, for manual review of ambiguous delivery.

- 2026-10-24: Unlock code v1 uses a fixed binary payload and a full Ed25519 signature in unpadded Base32 (148 characters including prefix), with per-project key IDs for rotation; copy/paste and QR scanning preserve offline public-key verification without truncating signatures for a short manual code. Contract: `docs/code-format.md`.
- 2026-10-24: Go with htmx on Cloud Run behind Firebase Hosting (the user's choice of a light, fast server on Firebase): Go starts fast in a small container, has Ed25519 in the standard library, and Xendit has an official Go SDK (Midtrans, chosen instead on 2026-10-26, has one too). Region `asia-southeast2` (Jakarta), close to the first buyers. Chosen over TypeScript on Firebase Functions (the user's choice): leaner and faster, few dependencies for money code, at the cost of a second deploy tool; TypeScript 7's Go compiler speeds up builds only, not the Node runtime.
- 2026-10-24: Xendit first (replaced on 2026-10-26, below).
- 2026-10-25: A signing key is provisioned as its 32-byte Ed25519 seed in hex, one environment variable per project and key id (`DAHLUNAS_KEY_<project>_<key id>`), so keys rotate per project without code changes. `cmd/mint new-key` writes a new seed to a 0600 file (refusing to overwrite) and prints only the public key, so the secret never reaches the terminal's scrollback.
- 2026-10-26: Midtrans first, instead of Xendit: Xendit's signup offers only legal entities (PT, CV, Yayasan and others), and the user has no company; Midtrans takes an individual ("Registrasi perorangan", category Software) with QRIS, GoPay, virtual accounts and cards. Its website rules (products with rupiah prices, terms, refunds, contact, checkout not sent to another site) put the shop on Dahlunas's own domain, which each project's website links to. Zeny is the second gateway (local methods plus international cards).
