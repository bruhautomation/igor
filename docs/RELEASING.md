# Releasing a version

Everything of a version is made from one commit, in one run of the [release](../.github/workflows/release.yml) workflow.

## The way

1. On a branch, change three files. `go test ./internal/panel` says when they do not agree.
   - `VERSION`
   - `version` in `homeassistant/config.yaml`
   - a new part at the top of `homeassistant/CHANGELOG.md`, with a part for each piece that changed, see below. It becomes the text of the release.
2. Open a pull request. **check** tests it, and **release** builds all files and publishes nothing.
3. Merge it when both are green. The run on `main` tests and builds once more, then publishes.

Home Assistant reads `config.yaml` from `main`, so it can offer the version before the app is there. An update started in those minutes fails, and
works when it is tried again.

### The parts of the changelog

| Part | What goes in |
|---|---|
| `### Home Assistant app` | what changes on the app's page or in what it does |
| `### Igor software` | what changes on the devices with the program alone. It also makes the app offer them the update |
| `### System software` | what a device only gets with a new system: `base/`, `chips/`, kernels, and what runs as root, such as `internal/setup` |
| `### Android app` | what is only in the Android app |
| `### iPad and iPhone app` | what is only in that app |

Leave out a part with nothing in it. `### System software` makes the app tell every device with an older system that there is a newer one, so use it
only for what matters to all of them. What needs a newer system and a newer program is named in both parts.

## What comes out

| | From | Waits for |
|---|---|---|
| The app, `ghcr.io/bruhautomation/{amd64,aarch64}-openigor` | `app` | the tests and all files below, except the one for iPad |
| `igor-<device>.tar.gz`, which `install.py` gets | `device` | |
| `igor-<device>.bin` for microcontrollers | `firmware` | |
| `igor-<version>.apk` for Android | `android` | |
| The release with its tag, and `SHA256SUMS` | `publish` | the app |
| `Igor-<version>.ipa`, not signed | `ios` | the release. It follows later, and is not in `SHA256SUMS` |

The app in Apple's store is sent by hand, see [APPSTORE.md](../ios/APPSTORE.md).

## When something fails

- **A test or a build:** nothing is published. For a passing fault, use **Re-run failed jobs**. Otherwise fix it on `main`, then start **release** by
  hand there: the tag moves to the repaired commit.
- **Only `ios`:** the release is out and complete without it. GitHub had no Mac free: **Re-run failed jobs**.
- **A version that is out has a fault:** make the next version. One that is out never changes.

To build everything without publishing, start **release** by hand on a branch.

## The key of the Android app

A device takes a new version only when it is signed with the same key as the one it has. That key is a file on the computer that built the first
version, by default `~/.android/debug.keystore` with the password `android`. **Keep a copy of it somewhere else.** Without it, everybody has to
remove the app and begin again.

With two secrets under Settings, Secrets and variables, Actions, each release brings the app by itself:

| Secret | What goes in |
|---|---|
| `IGOR_APK_KEY` | the file, in base64: `base64 -w0 ~/.android/debug.keystore` |
| `IGOR_APK_PASS` | its password |

The run refuses any other key. Without the secrets the release has no Android app and the run says so. Then build it with `tools/apk out` and add it:
`gh release upload v<version> out/igor-<version>.apk`.

## The systems

`homeassistant/systems.txt` names the signed systems that the app brings to devices over Wi-Fi. They change seldom, only when the program alone is not
enough. A kind of device that is not in the list does not get a system from the app, and the app says so when it is behind. Their key stays off GitHub, see [DESIGN.md](DESIGN.md), so they are made on your own computer:

1. `IGOR_SIGN=<the key> tools/build <device> out` makes `out/igor-<device>-<version>.igor`.
2. Offer them: `gh release create systems-<version> --prerelease --target <the commit they were built from> out/*.igor`.
3. Put their addresses and sums into `homeassistant/systems.txt`, and release a version.

Never commit a built file to a branch to get it into a release.
