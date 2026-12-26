# ExactChange Approver (Android)

A small Jetpack Compose app that demonstrates **hardware-backed approval** of an
ExactChange test run. It is the "something you have" factor: because ExactChange
sends attacker-shaped traffic, a run can be gated on an approval that only a
paired phone can produce.

## What it does

- On first launch it generates an **EC P-256 keypair inside the Android
  Keystore**, backed by **StrongBox** (a dedicated secure chip) when the device
  has one, otherwise the **Trusted Execution Environment**. The private key is
  non-exportable — it never leaves secure hardware, and the app can only ask the
  hardware to *sign*.
- It shows where the key lives (StrongBox / TEE / software) and a short
  public-key fingerprint for pairing.
- Given a **target** and a **run nonce**, it signs the canonical approval string
  with the device key and shows the **approval token** (an ECDSA signature),
  then verifies it locally so you can see it is valid.

The whole point: a server that holds this device's public key can verify the
token and allow the run, **without the private key ever touching the network.**

## Why it's here (the skill it shows)

Mobile security done properly: the Android Keystore, hardware-backed and
StrongBox keys, non-exportable private keys, and a clean ECDSA sign/verify
protocol — presented in a simple Compose UI with no unnecessary dependencies.

## Build

Requires the Android SDK and a JDK 17+ (this repo was built with JDK 21).

```bash
cd android
./gradlew :app:assembleDebug
# → app/build/outputs/apk/debug/app-debug.apk
```

`local.properties` (git-ignored) points Gradle at the SDK via `sdk.dir`.

Versions are pinned: Gradle 8.9, AGP 8.7.0, Kotlin 2.0.0, Compose BOM 2024.10.01,
`minSdk 28`, `compileSdk 35`.

## How it pairs with the ExactChange server (integration design)

This app is self-contained today; the server side is a small, well-bounded
addition that closes the loop:

1. **Pair once.** The phone shows its public key (Base64 X.509); the server
   stores it against an operator.
2. **Issue a nonce.** When someone asks the dashboard to run against a target,
   the server mints a short-lived `nonce` and shows it.
3. **Approve.** The operator enters the target + nonce here and taps *Approve*;
   the phone returns the token.
4. **Verify.** The server rebuilds the canonical string
   (`exactchange.approve␟<target>␟<nonce>`), verifies the ECDSA signature against
   the stored public key, checks the nonce is fresh, and only then runs.

The canonical format and the `SHA256withECDSA` scheme in `Approver.kt` are chosen
so a Go verifier (`crypto/ecdsa` + `crypto/x509.ParsePKIXPublicKey`) checks the
same bytes.

> The Keystore APIs require a real device or emulator to exercise end to end;
> the build produces the APK, and the sign/verify round-trip runs on-device.
