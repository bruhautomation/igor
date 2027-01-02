# Put the app on the App Store

One path, from an approved Apple account to a build Apple can review. Everything in the repository is
already set up for it; only the seven secrets are yours to add.

## Before you start

You need:

- An Apple Developer account that is approved (not "Pending"). Paying is not enough: it is active when you can
  sign in to [appstoreconnect.apple.com](https://appstoreconnect.apple.com) and see **Apps** and **Users and Access**
  in the top bar.
- Write access to this repository's GitHub secrets (Settings, Secrets and variables, Actions).

You do not need a Mac.

## 1. Register the bundle identifier

Open [developer.apple.com/account/resources/identifiers](https://developer.apple.com/account/resources/identifiers/list),
press **+**, pick **App IDs**, **App**, and enter:

| Field | Value |
|---|---|
| Description | `Igor` |
| Bundle ID | `io.github.bruhautomation.igor` (explicit) |
| Capabilities | none |

Press **Continue** and **Register**. This identifier is forever; changing it later means a new app.

## 2. Create the app in App Store Connect

Open [appstoreconnect.apple.com/apps](https://appstoreconnect.apple.com/apps), press **+**, **New App**, and enter:

| Field | Value |
|---|---|
| Platforms | iOS |
| Name | `Igor` (up to 30 characters; can be changed before the first release) |
| Primary Language | English (U.S.) |
| Bundle ID | `io.github.bruhautomation.igor` |
| SKU | `igor-ios` (any string, never shown) |
| User Access | Full Access |

If Apple says the name is taken, try `Igor — Home Assistant`, `Igor for Home Assistant`, or another one; only the
Name has to be unique, the Bundle ID does not.

## 3. Make an App Store Connect API key

Open [appstoreconnect.apple.com/access/integrations/api](https://appstoreconnect.apple.com/access/integrations/api),
**Team Keys**, press **Generate API Key**, and enter:

| Field | Value |
|---|---|
| Name | `Igor CI` |
| Access | **App Manager** |

Press **Generate**, then **Download API Key**: a `.p8` file. You get to download it once. Keep it.

Write down the **Key ID** (ten characters, next to the key) and the **Issuer ID** (at the top of the page, a UUID).

## 4. Find your Team ID

Open [developer.apple.com/account](https://developer.apple.com/account). Top right, under your name: your Team ID, ten
characters, letters and digits.

## 5. Add the seven secrets to GitHub

Open this repository on GitHub, **Settings**, **Secrets and variables**, **Actions**, **New repository secret**, and
add:

| Secret | What goes in |
|---|---|
| `IOS_TEAM_ID` | the ten-character Team ID |
| `IOS_ASC_KEY_ID` | the ten-character Key ID of the API key |
| `IOS_ASC_ISSUER_ID` | the UUID Issuer ID of the same key |
| `IOS_ASC_KEY_P8` | the whole `.p8` file, opened in a text editor and pasted (with the `-----BEGIN PRIVATE KEY-----` lines) |
| `IOS_DIST_P12` | your Apple Distribution certificate with its key, as a `.p12`, in base64 |
| `IOS_DIST_P12_PASSWORD` | the password of the `.p12` |
| `IOS_DIST_PROFILE` | the App Store provisioning profile named `Igor App Store`, in base64 |

## 6. Send a build to TestFlight

Open **Actions**, pick **ios-appstore**, press **Run workflow** on `main`. It takes about fifteen minutes. A green
check means the .ipa is on Apple's side.

Open App Store Connect, the app, **TestFlight**. The build appears in **iOS Builds** within ten minutes, with the
status *Processing*. When it is *Ready to Submit*, Apple has accepted it.

If it says *Missing Compliance*, open the build and answer **No** to the encryption question: the app's `Info.plist`
declares no uses of non-exempt encryption. Apple then asks no further.

## 7. Fill the App Store fields

Open the app, **App Information**. Fields to fill:

| Field | How to fill |
|---|---|
| Subtitle | Up to 30 characters, see [metadata.md](metadata.md) |
| Category | **Primary**: Utilities. **Secondary**: Lifestyle |
| Age Rating | press **Edit**, answer **None** to every question |
| Privacy Policy URL | a page you host, see below |
| Content Rights | **Yes**, it has third-party content, and you have the rights: the parts in [NOTICE](../NOTICE) and what people show from their own Home Assistant. Read there what the wake word model allows |

Open **App Privacy**, **Get Started**, and declare:

| Data | How it is used |
|---|---|
| Microphone audio | used by the app, not collected. Tick **Data Not Collected** for it |
| Camera | same, tick **Data Not Collected** |
| Local network | not personal data, nothing to declare |

A short text for each field is in [metadata.md](metadata.md). The Privacy Policy URL must answer: the file
[privacy.md](privacy.md) is ready to serve at
`https://www.bruhautomation.com/igor/privacy`; put it there, or host it where you like.

Open the version (left sidebar, **iOS App**), and fill:

| Field | What |
|---|---|
| Promotional Text | up to 170 characters, see metadata.md |
| Description | up to 4000 characters, see metadata.md |
| Keywords | up to 100 characters, see metadata.md |
| Support URL | `https://www.bruhautomation.com/igor` |
| Marketing URL | the same, or leave empty |
| What's New in This Version | what changed since the last build |
| Screenshots | see **Screenshots** below |
| App Icon | already in the build |
| Build | pick the TestFlight build that is Ready to Submit |

## 8. Screenshots

Apple wants at least one screenshot for one iPhone size (6.9" or 6.7") and one iPad size (13" or 12.9"). The
`ios` workflow takes them when you start it by hand with **simulator** on: open its run, **Artifacts**, **pictures**. The files are
`iPhone-first.png`, `iPhone-panel.png`, `iPad-first.png`, `iPad-panel.png`. They are ready to upload.

For App Store review, Apple may ask for more (up to ten of each size). Add them through the same page.

## 9. Submit for review

Press **Add for Review** at the top right of the version page, then **Submit to App Review**. Apple answers in about
one day. If they ask a question, they write it here, under the version.

Releasing to the store is one more press, **Release to App Store**, once Apple has accepted the build.

## Sending a new version later

1. Bump the version in `VERSION`.
2. Merge to `main`. The release adds the unsigned .ipa by itself, see [RELEASING.md](../docs/RELEASING.md).
3. **Actions**, **ios-appstore**, **Run workflow**. About fifteen minutes.
4. App Store Connect, the app, **+ Version**, fill **What's New**, pick the new build, **Submit to App Review**.

That is every release.
