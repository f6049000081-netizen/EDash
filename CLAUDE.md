# EDash: working notes for Claude

Wallet-centred super app for Ethiopia and the diaspora. The original brief is `Master Prompt.docx`. Read `README.md` (project) and `backend/README.md` (service) before changing code; they describe the design and current state in detail.

**Name.** The app is called **EDash** (Amharic ኢዳሽ), renamed from Gebeya One on 2026-11-22. Everything people see says EDash. Identifiers were kept on purpose, because changing them would install a separate app, sign everyone out or break registered keys: the Android `applicationId` and iOS bundle ID `one.gebeya.*`, the Dart package `gebeya_one`, the token issuer and audience `gebeya-one`, the payment-confirmation prefix `gebeya-one/confirm/v1`, the UUID namespaces under `https://gebeya.one/`, the QR GUID `one.gebeya.pay`, and the `g1` cookie, container and volume names. The example domains (`api.gebeya.one` and so on) stay until a real domain is chosen.

## Hard rules from the brief

- Financial services must go through properly licensed banking, payment and financial providers. **Never simulate real financial transactions.** Rails without real partner credentials must answer `rail_unavailable`. Test doubles live only in tests (for example `internal/rails/telebirr/telebirrtest`).
- Order of work: competitor analysis and architecture, then design system and hi-fi UI, then implementation. All three design phases are done.
- Languages: Amharic, Afaan Oromo, Tigrinya, English. ETB first, plus multi-currency and diaspora remittance.

## Progress (update this list when a milestone lands)

1. **Design deliverables (claude.ai artifacts).** The links are in `README.md`: competitive analysis and architecture, design system, consumer app prototype, merchant and admin consoles.
2. **Data model.** `db/schema.sql` (PostgreSQL 16).
3. **API contract.** `api/openapi.yaml` (OpenAPI 3.1).
4. **Ledger and payments** (Go): double-entry ledger, P2P and QR payments, risk holds, PIN lockout, idempotency, outbox.
5. **Sign-in service:** SMS codes, device binding, Ed25519 access tokens, rotating refresh tokens, PIN set/change/reset, and a 24 h payment hold after a PIN reset.
6. **telebirr top-ups and daily reconciliation.** Switched off until merchant credentials are set. The wire details still to confirm against the telebirr merchant agreement are listed in `backend/README.md`.
7. **Backend round for the app:** activity feed, KYC limit enforcement (values still to come from compliance) and `PATCH /v1/me`.

8. **Flutter consumer app** in `app/`: sign-in, PIN, home, send, QR pay, telebirr top-up, activity and profile, in four languages. `flutter analyze` is clean and 48 tests pass. Run it with `app/flutterw.sh` (Flutter runs in Docker from the `g1flutter` volume). A debug APK builds with `./flutterw.sh 'flutter build apk --debug ...'` (Android SDK and JDK 17 in the `g1android` volume). Tested on a real Android phone against the dev server (`backend/run-dev.sh`) on 2026-11-21 (the APK has the PC's address built in: rebuild with `API_BASE_URL` when the PC changes network; on the phone's hotspot it was `192.168.43.97` on 2026-11-22): sign-in, PIN, balance, QR pay and send to a phone number all worked. Test money comes from `backend/dev-topup.sh` (sandbox rail).

9. **Outbox relay and notifications** (2026-11-22): relay to Kafka or in-process (`internal/outbox`), notifications service with am/en text, in-app list and bell, push tokens, Firebase sender (off until a Firebase project exists). Tested on the phone: the bell showed Abebe's notifications.

10. **DPoP and biometric confirmation** (2026-11-22): sessions bound to a hardware key (RFC 9449), payments confirmable with a biometric-gated key registered with the PIN. Android only (`MainActivity.kt`); iOS still uses bearer tokens and the PIN.

11. **Merchant payouts** (2026-11-22): batching of unpaid QR sales into payouts (reserved in the ledger), payout accounts (owner + PIN, 48 h cooling-off, notifications), sending through a `payouts.Rail` (none connected: `rail_unavailable`), retries and holds, payout history API.

12. **Merchant sign-up and Business screens** (2026-11-22): KYB application, approval (`Approve`: merchant number with Luhn digit, EMVCo static QR; dev-only `backend/dev-approve-merchant.sh`), roles, today's summary, payments received; in the app, Profile → Business (apply, shop screen with QR, payouts, payout account with PIN).

13. **Operations console** (2026-11-22): `cmd/ops` on port 8090, `internal/ops` (rules) and `internal/opsweb` (pages). Staff sign in with OpenID Connect (Dex in dev: `backend/run-ops-dev.sh`, passwords in `backend/.dex/passwords.txt`), hardware-key check via `OPS_REQUIRED_AMR`. Roles and grants from the permission matrix, maker-checker requests with notes and a 72 h lapse, hash-chained audit log. Actions: approve, reject, suspend and reinstate merchants, release held payouts. Signed in through Dex on 2026-11-22.

14. **KYB documents** (2026-11-22): `internal/kyb`. Owners send photos from the app (Business screen, `image_picker`), checked by content, encrypted with AES-256-GCM and kept in any S3-compatible store (`S3_*`, `DOCS_KEYS`; SeaweedFS in dev via `backend/dev-storage.sh`). Staff open, accept or reject them in the console; approval waits for the required documents. Allowed-but-refused console actions are audited as `failed`. Checked live on 2026-11-22 against the dev servers, from upload to approval. Still open: the production storage provider.

15. **Risk cases and staff management** (2026-11-22): held payments and top-ups open risk cases (`FR-` numbers, one open case per customer, 4 h or 24 h due time). In the console: take, notes, release a held payment (second person; `payments.ReleaseHeldTx` posts it then), decline, freeze or unfreeze the customer (they're notified), resolve, escalate to AML. Staff page: invite, roles, suspend, reinstate, all needing a second super admin, never on yourself. Dev has a second super admin (`selam.admin`). Checked live on 2026-11-22: held payment, case, Dawit's release request, Tsion's approval, payment succeeded.

16. **Commerce** (2026-11-22): `internal/commerce`. Shops (open, pickup/delivery, fee, area), products (price, shelf, optional stock, hidden or archived), orders paid into a platform `order_escrow` account and paid to the shop only on handover (the customer's 4-digit code, or the customer's "I have my order" after 5 wrong tries), and cancellations refunded at once with the stock returned. Unpaid orders lapse after 30 min, and paid orders the shop doesn't accept within 20 min are refunded. Notifications in am/en. App: Explore lists shops, plus basket, checkout, order tracking and My orders; Business → Orders and Products and ordering. Checked live on 2026-11-22.

17. **Web business console** (2026-11-22): `cmd/business` on port 8070 and `internal/bizweb`, following the merchant console design: Home, Orders (live and done, accept, ready, hand over with the code, decline with a note), Products, Storefront, Payments and payouts, in English and Amharic. Sign-in has no password: the browser shows a code, a shop member approves it in the app with their PIN (Business → Sign in on a computer), and sessions follow the member's role and end when they leave the shop. Run with `backend/run-business-dev.sh`. Checked live on 2026-11-22.

18. **Unfinished orders** (2026-11-22): accepted orders not handed over are reminded after 24 h (`order.overdue`) and passed to operations after 72 h (`order.review`); nothing is settled automatically. Console page "Unfinished orders" (`orders.settle`): refund the customer (`not_completed`) or pay the shop, each with a second person. The app, the web business console and notifications (am/en) show both states. Checked live on 2026-11-22.

19. **Product photos** (2026-11-22): `internal/photos` re-encodes uploads (JPEG/PNG/WebP, 10 MB, 40 MP) into 1200 px and 320 px JPEGs without EXIF/GPS, stored in the S3 bucket `S3_PHOTOS_BUCKET` (default `product-photos`) and served publicly by `GET /v1/products/{product}/photos/{photo}` (current photo only, cached for good). Added in the app (Business → Products) and the web business console; customers see thumbnails in the shop. Checked live on 2026-11-22.

20. **Delivery times** (2026-11-22, version 0.4.0): `commerce/slots.go`. Shops that deliver can offer times (1–4 h, between set hours, Addis Ababa time, 1–50 orders each, up to 7 days ahead, with notice), set in the app (Business → shop settings) or the web console (Storefront). Customers pick a time at checkout (`GET /v1/shops/{id}/slots`, `slot_start` on the order); full times are refused with 409 and two customers can't take the last place (advisory lock per shop and time). Unpaid and cancelled orders free their place. Overdue reminders count from the end of the booked time. Shown on orders in the app and the console. Checked live on 2026-11-22.

21. **Team and roles** (2026-11-22, version 0.5.0): `merchants/team.go`, `merchant.invitations`. Owners invite by phone number as manager, cashier or accountant (7 days, waiting for numbers without an account, at most 50 members and 20 open invitations), cancel, change roles and remove people; others can leave, which ends their console sessions. The person accepts or declines in the app (Profile → Team invitations). Team pages in the app (Business → Team) and the web business console, notifications in am/en. Checked live on 2026-11-22.

22. **Signed-in devices** (2026-11-22, version 0.6.0): `identity/devices.go`. `GET /v1/me/devices` lists phones with a live session (model, last active, fingerprint payments). Signing one out, or all others, needs the PIN and ends its sessions, push token and biometric key at once, with an `identity.device_signed_out` notification (am/en). The app sends the phone's real maker and model at sign-in. Profile → Signed-in devices also lists the business console computers. Checked live on 2026-11-22.

23. **Android key attestation** (2026-11-22, version 0.7.0): `internal/keyattest` (Google roots embedded, revocation list, KeyDescription parsing) and `identity/keycheck.go`. The app makes a fresh DPoP key per sign-in with a challenge from the challenge ID and sends the Keystore chain; the biometric key is attested against the session's DPoP thumbprint. Outcome, boot state and patch level are kept on the device. `KEY_ATTESTATION=record|require|off` (dev: record), `DPOP_REQUIRED` now takes platforms (`android`). Test chains come from `keyattest/keyattesttest`. Checked on 2026-11-22 with the user's Samsung SM-F731B: StrongBox, verified boot, locked bootloader.

24. **Payee lookup limits** (2026-11-23, version 0.8.0): `payments/lookups.go`, `payments.payee_lookups`. Transfers by phone number count distinct new numbers per account and per phone (20/h, 50/day, 15/day without an account; people already paid or paid by don't count), 429 `rate_limited` with `Retry-After`, a risk case when a daily limit is reached. The app shows the message in am/en.

25. **Reconciliation exceptions in the console** (2026-11-24): `recon.exceptions` (stored at import: amount differs, not settled on our side, no record of ours, missing from the statement), console page Reconciliation (`ops/recon.go`, `opsweb/web/pages/recon.html`) with the open list, recently resolved and the last 30 statements, resolved with a reason and a note under `recon.resolve` (audited, no money moved). Test-only data: no statements are imported in dev until telebirr sends real ones.

26. **Afaan Oromo and Tigrinya everywhere** (2026-11-24, version 0.9.0): all 431 app texts, all 113 notification texts and the sign-in SMS in both languages, as first drafts for a native-speaker check. Tests fail if any language misses a text or a placeholder (`app/test/l10n_test.dart`, `notify/texts_test.go`) or if an SMS doesn't fit one message (`identity/otptext_test.go`). The web business console stays English and Amharic.

27. **Release hardening and SIM-swap guard** (2026-12-12): release builds need the real signing key (`android/key.properties`, Gradle refuses otherwise), R8 shrinking and obfuscation, Dart `--obfuscate` (`app/build-release.sh`, HTTPS only). Screenshots are blocked app-wide (`FLAG_SECURE`) except on the shop QR sheet (`AllowScreenshots`). New risk rule `NEW_DEVICE_NEW_PAYEE`: for 24 h after a second phone signs in, its payments to payees the account didn't know before are held once over ETB 1,000.

28. **Malware scanning of KYB documents** (2026-12-13): `kyb/scan.go` talks to ClamAV's clamd (`CLAMAV_ADDR`) at upload (malware: 422 `file_rejected`, not stored) and again at every staff opening; no answer means nothing is taken or opened. Required outside dev; `backend/dev-clamav.sh` runs it in dev. The console shows each document's scan result.

**Next on the roadmap:** nothing left that can be built without outside help. Candidates: a reconciliation and risk summary on the console's Overview page, or ledger corrections with maker-checker once real statements show what's needed. Also open: the iOS Secure Enclave side and App Attest (needs a Mac), production device-key settings (`KEY_ATTESTATION=require`, `DPOP_REQUIRED=android`, `ANDROID_SIGNER_SHA256`), and a licensed payout partner. Waiting on others: a native-speaker review of the Afaan Oromo and Tigrinya text (now complete drafts), and a Firebase project for lock-screen pushes. Telebirr go-live work is listed under "Next" in `backend/README.md`.

## Running things (Windows; Go is NOT installed, everything runs in Docker)

Docker Desktop may need starting first: `Start-Process "C:\Program Files\Docker\Docker\Docker Desktop.exe"`.

```sh
# database (container is --rm: data is gone when it stops, and that's fine)
docker network create g1net
docker run -d --rm --name g1db --network g1net -e POSTGRES_PASSWORD=test postgres:16.4
docker exec -i g1db psql -q -U postgres -v ON_ERROR_STOP=1 < db/schema.sql

# tests, from backend/ (Git Bash: MSYS_NO_PATHCONV=1 and $(pwd -W) are needed)
MSYS_NO_PATHCONV=1 docker run --rm --network g1net -v "$(pwd -W):/src" -v g1gomod:/go/pkg/mod \
  -v g1gocache:/root/.cache/go-build -w /src \
  -e TEST_DATABASE_URL=postgres://postgres:test@g1db:5432/postgres -e GOTOOLCHAIN=auto golang:1.23.4 \
  sh -c 'gofmt -l . ; go vet ./... && go test -race -count=1 ./...'

# contract lint
npx -y @redocly/cli@1.25.0 lint api/openapi.yaml   # expect "valid", 24 style warnings
```

There is no migration tool yet. Schema changes go straight into `db/schema.sql`, and tests run against a fresh load of it.

## Gotchas seen in this repo

- The backend needs Go 1.27.4 (`go.mod`). The dev scripts still use the `golang:1.23.4` image and pass `-e GOTOOLCHAIN=auto`, so Go fetches 1.27.4 into the `g1gomod` volume once; without that flag the image refuses to build. The production `Dockerfile` uses `golang:1.27.4`.
- Use `127.0.0.1`, not `localhost`, for the dev servers from Windows: `localhost` tries IPv6 first, and Docker Desktop's IPv6 port forwarding can stall for minutes after a container restart.
- `gitleaks` flags one forged test token in history; `.gitleaksignore` lists it. Run `docker run --rm -v "$(pwd -W):/repo" zricethezav/gitleaks:v8.21.2 git /repo` before pushing.

- Python on Windows writes CRLF in text mode, which gofmt flags. Open files with `newline=''`.
- In Bash heredocs, a backslash before a newline can get eaten before Python sees it. For edits containing `\`, write the script to a file first.
- Writing `"\ufeff"` through the Write tool produced a literal BOM, which Go rejects. Use the escape text instead.
- Integration tests share one database across runs. Every test must use fresh random phone numbers, IDs and dates (see the existing helpers).
