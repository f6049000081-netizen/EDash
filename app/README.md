# EDash: consumer app (Flutter)

The wallet app for Android and iOS, built on the approved design system and connected to the Go API in `../backend`.

## What's in it

| Screen | What it does | API |
| --- | --- | --- |
| Sign-in | Phone number (Ethiopian numbers in any common form, or `+country` for the diaspora), 6-digit SMS code, language picker | `POST /v1/auth/otp`, `/v1/auth/otp/verify` |
| PIN setup | 6-digit PIN entered twice; the server rejects weak PINs | `PUT /v1/auth/pin` |
| Home | Greeting, balance card (can be hidden), Send / Scan / Add money, five most recent items | `/v1/wallet/balances`, `/v1/activity`, `/v1/me` |
| Send | Recipient's phone and amount, then review (verified name, fee, total), PIN, result | `POST /v1/payment-intents` (`payee_phone`), `/confirm`, `/cancel` |
| Scan to pay | Camera QR scan, merchant's verified name, amount unless the QR fixes it, then the same review/PIN/result | `POST /v1/qr/resolve`, `/v1/payment-intents` |
| Add money | telebirr top-up: opens telebirr's checkout and waits for the server to confirm | `POST /v1/topups`, `GET /v1/payment-intents/{id}` |
| Activity | All / Money / Orders filters, cursor paging, status pills | `GET /v1/activity` |
| Profile | Name, email, language, remaining limits, change PIN, sign out | `GET/PATCH /v1/me`, `PUT /v1/auth/pin` |

Bottom navigation follows the design: Home, Explore, a raised centre **Pay** button, Activity and Profile. Explore says plainly that services will appear as partners join; it shows no placeholder services.

## How it handles money

- **Amounts.** Amounts are integers in minor units (santim), as the API sends them. Doubles are never used. Amounts are shown as `ETB 1,250.00` with tabular figures, and screen readers hear "1250 Ethiopian birr".
- **No simulated money.** The app never credits a wallet itself.
  - A top-up only opens telebirr. The balance changes when the server has confirmed the payment with telebirr.
  - Until the telebirr merchant agreement is live, the server answers `rail_unavailable`, and the app says top-ups aren't available yet.
- **Idempotency.**
  - Every state-changing call carries an `Idempotency-Key`.
  - A retry of the same request reuses its key; a changed request gets a new one. So a timeout followed by a retry can't create two payments.
- **The review screen comes first.** The recipient's verified name, the fee and the total appear before the PIN is asked for. Leaving the review screen cancels the unconfirmed payment.
- **Failures.** A failure says what went wrong. Where the server says money was not taken (`charged: false`), the app says so too.
- **Tokens.**
  - The refresh token lives in the Android Keystore or the iOS Keychain (`flutter_secure_storage`). The access token is kept only in memory.
  - When several calls get a 401 at once, they share one refresh. Refresh tokens rotate, and reusing an old one revokes the whole session.

## Languages

There are four: Amharic (the default), Afaan Oromo, Tigrinya and English. All copy is in `lib/l10n/strings.dart`.

- **English and Amharic** are complete.
- **Afaan Oromo and Tigrinya are complete first drafts** (all 431 texts, since 0.9.0). A native-speaking translator must review both before release. `test/l10n_test.dart` fails if any language is missing a text, so new screens can't quietly fall back to English.
- **Framework labels.** Flutter ships its own Material labels (back, paste and so on) for Amharic and English but not for Afaan Oromo or Tigrinya, so those labels show in English.
- **Ge'ez script.** Amharic and Tigrinya use the design system's Ethiopic text styles, one step larger with taller lines. Noto Sans Ethiopic is the fallback in every font stack, so mixed-script text renders.
- **Dates.** Dates are numeric for now (`Today, 08:42`, `18/11/2026, 08:42`). The design's `Mon 18 Nov` format and the Ethiopian calendar setting are still to do.

## Build and run

Flutter isn't installed on this machine. `flutterw.sh` runs Flutter inside Docker:
- The SDK lives in the `g1flutter` volume. It was unpacked from the official `flutter_linux_3.24.5-stable.tar.xz`, checked against its published SHA-256.
- Packages are cached in the `g1pub` volume.

```sh
# from app/ (Git Bash)
./flutterw.sh 'flutter pub get && flutter analyze && flutter test'   # expect: No issues found, 20 tests pass
```

To rebuild the SDK volume:
1. Download the tarball from `storage.googleapis.com/flutter_infra_release/releases/stable/linux/`. On a flaky connection, `curl -C -` resumes.
2. Check its SHA-256 against `releases_linux.json`.
3. Unpack it into `g1flutter` at `/opt/flutter`.

To build a debug APK:

```sh
./flutterw.sh 'flutter build apk --debug --dart-define=API_BASE_URL=http://10.0.2.2:8080'
# -> build/app/outputs/flutter-apk/app-debug.apk (about 100 MB, all four CPU types)
```

- **Which address to use:** `10.0.2.2` is the host machine as seen from the Android emulator. A physical phone needs the PC's address on the local network (for example `http://192.168.1.20:8080`), and the API must listen on that interface.
- **Android SDK and Java:** both live in the `g1android` volume, with Java at `/sdk/jdk17`. The SDK has the command-line tools, platform 34, build tools 34.0.0 and platform tools. Gradle and its dependencies are cached in `g1gradle`.
- **Gradle download:** the wrapper uses `gradle-8.3-bin.zip`. On a flaky connection, download it with `curl -C -` and copy it into `/root/.gradle/wrapper/dists/gradle-8.3-bin/dxjbbhstwasg8cbags9q7cvli/`.
- **NDK:** `ndkVersion` is left unset in `android/app/build.gradle`, so builds don't download the 1 GB NDK and plugin native libraries are packaged unstripped. Set it again before a release build.

Platform settings:
- **Android:** internet and camera permissions, with the camera marked optional. App backup is off. Plain HTTP is allowed only by the debug manifest, for a local API. There's a `queries` entry so the telebirr checkout link can open.
- **iOS:** the camera prompt text, and local-network HTTP for development.

Production builds must point `API_BASE_URL` at an `https` address.

## Device keys (Android)

- **DPoP.** At each sign-in the app creates a fresh P-256 key in the Android Keystore (StrongBox when the phone has it), attested with a challenge from the sign-in, sends its certificate chain so the server can check it's in secure hardware, and signs a proof for the sign-in and for every request after it. The server then refuses the session's tokens without that key. Signing out deletes the key; the next sign-in makes a new one. Sessions from before this version are bound at their next refresh.
- **Fingerprint or face confirmation.** Profile → "Confirm payments with fingerprint or face" (shown only on phones with a strong biometric sensor). Turning it on asks for the PIN, creates a second key that works only after the phone's biometric check (attested and tied to the session's DPoP key), and registers its public key with the chain. Paying then shows the system prompt; "Use PIN", a failed check or a refusal from the server falls back to the PIN pad. Adding a fingerprint to the phone, or a PIN reset, turns it off.
- `minSdk` is 23 (Android 6), which hardware-backed EC keys need.
- **Signed-in devices** (Profile → Signed-in devices): the phones signed in to the account, with their maker and model (sent at sign-in from `Build.MANUFACTURER` and `Build.MODEL`), when each was last active, and whether fingerprint payments are on. Phones whose sign-in key was proven to be in secure hardware say so. Other phones sign out with the PIN, one at a time or all at once. Computers signed in to the web business console are listed below with their own Sign out.

## Business (merchant) screens

Profile → Business opens the shop for anyone who belongs to one, or the application form for anyone who doesn't.

- **The shop screen** follows the merchant app design. It shows sales today and a "Show my QR" button, which displays the shop's EMVCo QR in black on white even in dark mode. The payments received refresh every 15 seconds.
- **Owners, managers and accountants** also see the next payout, the payout account and the payout history.
- **Owners** can change the payout account with their PIN. The sheet explains the 48-hour wait.
- **While the application is reviewed**, owners and managers see the documents it needs and what happened to each (not sent, being checked, accepted, or rejected with the reason). Owners send each one as a photo, taken with the camera or picked from the gallery (`image_picker`), scaled to at most 2400 px. Uploads can take up to 3 minutes.
- **Orders and products** (Business → Orders in the app). The orders screen lists orders in progress, with new ones highlighted and their accept-by time, and finished ones. It refreshes every 15 seconds. Cashiers, managers and owners accept orders, mark them ready (or packed, then sent out, for delivery), hand them over by typing the customer's four-digit code, or decline or cancel them with a note to the customer. Accountants only view.
- **Products and ordering** (owners and managers): taking orders on or off, pickup and delivery with the fee and area, and products with price, shelf, optional stock, hidden or removed.
- **Product photos** (Business → Products, then a product): Add photo takes a picture or picks one from the gallery and uploads it at once; Change photo and Remove photo too. Customers see the thumbnails in the shop, and shops see them in their product list.
- **Delivery times** (shop settings, under Delivery): turn on "Delivery times", then choose the first delivery, when the last one ends, how long each time is, how many orders each can take, how far ahead customers can book and how much notice you need. Orders show their booked time.
- **Sign in on a computer** (Business → Sign in on a computer): type the code the web business console shows, check which browser it is, and approve with the PIN. The same screen lists the computers signed in, each with Sign out.
- **Team** (Business → Team, for owners and managers): who works at the shop, with masked numbers. Owners invite someone by phone number as manager, cashier or accountant (with what each role can do), cancel open invitations, change roles and remove people. Members who aren't owners can leave the shop from the shop screen.
- **Team invitations** appear above Business in the profile, with a count. Each shows the shop, who invited you and the role, with Accept and Decline. Accepting opens the shop.
- **Not built yet:** promotions and insights from the design.

## Shops and orders (customers)

- **Explore** lists the shops taking orders, and links to My orders.
- **A shop** shows its products by shelf, with Add and −/+ buttons that stop at the stock, and "Sold out". A closed shop shows its products but takes no orders.
- **Checkout** shows the basket, pickup or delivery (address required, with a landmark), a note, and the totals. Paying uses the same fingerprint-then-PIN confirmation as any payment (`confirmPayment` in `screens/pay.dart`). If the customer backs out of the PIN, the order is cancelled so its stock is free again. At shops with delivery times, delivery orders also need a time: they're grouped by day (Today, Tomorrow, then the date), in Addis Ababa time, with full ones shown but not selectable. If the time fills up meanwhile, the list reloads.
- **The order screen** shows the steps, the four-digit handover code in large print, the shop's note if it cancelled, and "I have my order" or "Cancel order" when they're allowed. It refreshes every 15 seconds until the order is finished. An order accepted a day ago and not handed over says so and points to "I have my order"; after three days it says our team is checking and the money is safe. The shop's order list shows the same two states.

## Signing key for dev builds

Debug APKs are signed with the debug keystore kept in the `g1androidhome` Docker volume (`/root/.android`). Keep that volume: a build signed with a different key can't be installed over the app already on a phone ("App not installed"), and the old app has to be uninstalled first. Release builds use the real upload key (next section).

## Release builds

`./build-release.sh https://api.example.com` builds the Play Store bundle (`build/app/outputs/bundle/release/app-release.aab`) with:
- **The release signing key, never the debug key.** Gradle refuses a release build without `android/key.properties` (git-ignored). Make the key once, keep it in the company secrets store with a backup, and enrol it in Play App Signing:
  ```sh
  keytool -genkeypair -v -keystore android/upload-keystore.jks -keyalg RSA -keysize 4096 -validity 10000 -alias upload
  ```
  `android/key.properties` (paths relative to `android/app/`):
  ```
  storeFile=../upload-keystore.jks
  storePassword=...
  keyAlias=upload
  keyPassword=...
  ```
  Then set the server's `ANDROID_SIGNER_SHA256` to the Play app signing certificate (Play Console → App integrity), so key attestation refuses modified copies of the app.
- **R8** shrinks and obfuscates the Kotlin side and removes unused resources (`android/app/proguard-rules.pro`), and **`--obfuscate`** renames the Dart code. Keep `build/symbols/` from each release (git-ignored, never shipped) to read crash stack traces: `flutter symbolize -i <trace> -d build/symbols/app.android-arm64.symbols`.
- **HTTPS only:** the script refuses an `http://` API address, and the release manifest doesn't allow plain HTTP.

**Screenshots are blocked** everywhere in the app (`FLAG_SECURE` in `MainActivity.kt`): no screenshots or screen recording, nothing for other apps to capture, and a blank card in the recent-apps view. The shop's QR code sheet allows them while it's open (`AllowScreenshots` in `lib/core/screen_privacy.dart`), so shops can print or share it. This applies to debug builds too, so for screenshots during development use the QR sheet or turn it off locally.

## Not done yet

- Device attestation. At sign-in the app sends a random install ID, kept in secure storage, as the device `attestation`. That's enough for the dev server, which only uses it to recognise the device. Production needs Play Integrity and App Attest tokens, and the production verifiers reject an install ID.

- Device keys on iPhone. Android keeps a DPoP key and a biometric-gated payment key in the Android Keystore (`MainActivity.kt`, channel `gebeya/device_keys`). The iOS side (Secure Enclave) isn't written yet, so on iPhone the app uses bearer tokens and the PIN.
- Push notifications to the lock screen. The bell and the notifications list work (polled every 30 seconds while the app is open). Pushes need a Firebase project: add `google-services.json` and the Firebase messaging plugin, then send the token to `PUT /v1/devices/current/push-token`.
- Request money, bills and airtime. Their backend modules don't exist yet.
- PIN reset by SMS code. The server supports it, but the app has no screen for it yet.
- The Ethiopian calendar and localized date formats.
- Review of the Afaan Oromo and Tigrinya copy, as above.
