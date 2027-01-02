# Releasing a version

Everything of a version is made from one commit, in one run of the [release](../.github/workflows/release.yml) workflow.

## The way

1. On a branch, change these files. `go test ./internal/panel` says when they do not agree.
   - `VERSION`, and `OS` when Igor OS changed
   - `version` in `homeassistant/config.yaml`
   - a new part at the top of `homeassistant/CHANGELOG.md`, with a part for each piece that changed, see below. It becomes the text of the release.
2. Open a pull request. **check** tests it, and **release** builds all files and publishes nothing.
3. Merge it when both are green. The run on `main` tests and builds once more, then publishes.

Home Assistant reads `config.yaml` from `main`, so it can offer the version before the app is there. An update started in those minutes fails, and
works when it is tried again.

### The parts of the changelog

| Part | What goes in |
|---|---|
| `### Igor Hub` | what changes on its page or in what it does |
| `### Igor` | what changes on the devices with the program alone. It also makes Igor Hub offer them the update |
| `### Igor OS 2`, with its number | what a device only gets with a new Igor OS |
| `### Igor for Android` | what is only in that app |
| `### Igor for iPad and iPhone` | what is only in that app |

Leave out a part with nothing in it. What needs a newer Igor OS and a newer Igor is named in both parts.

### When Igor OS changes

`OS` has its number. Raise it by one when `base/` (but not `base/esp`), `chips/`, a device's `build` or `kernel/`, `cmd/igorstart`, `internal/setup` or `internal/update` changed in a
way that devices need. Then:

- Give the changelog a part `### Igor OS <number>`. Every device with an older one is then told that it needs an update, so do not raise the number for what nobody
  would notice.
- That is all. The release signs Igor OS for each model and Igor Hub brings it to the devices, see [Igor OS over Wi-Fi](#igor-os-over-wi-fi).

## What comes out

| | From | Waits for |
|---|---|---|
| Igor Hub, `ghcr.io/bruhautomation/{amd64,aarch64}-openigor` | `app` | the tests and all files below, except the one for iPad |
| `igor-<device>.tar.gz`, which `install.py` gets | `device` | |
| `igor-<device>.bin` for microcontrollers | `firmware` | |
| `igor-<version>.apk` for Android | `android` | |
| `igor-os-<device>-<number>.igor` and `systems.txt`, in a release of their own, `igor-os-<number>` | `igor-os` | the tests and the files above. Only for what is not there yet |
| The release with its tag, and `SHA256SUMS` | `publish` | the app |
| `Igor-<version>.ipa`, not signed | `ios` | the release. It follows later, and is not in `SHA256SUMS` |

The app in Apple's store is sent by hand, see [APPSTORE.md](../ios/APPSTORE.md).

## When something fails

- **A test or a build:** nothing is published. For a passing fault, use **Re-run failed jobs**. Otherwise fix it on `main`, then start **release** by
  hand there: the tag moves to the repaired commit.
- **Only `ios`:** the release is out and complete without it. GitHub had no Mac free: **Re-run failed jobs**.
- **Something after `igor-os`, in a version with a new Igor OS:** its files are out, and the next run keeps them. When the repair changes Igor OS itself, delete the
  release `igor-os-<number>` first, if no Igor Hub that names it is out.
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

## Igor OS over Wi-Fi

Each release makes sure that there is a release `igor-os-<number>` for the number in `OS`, with a signed file for each model that the job `device` builds and
`systems.txt`, the list of them. Nothing is built for it: `igor-<device>.tar.gz` holds the same Igor OS. Igor Hub carries the list, and fetches the file for a device
from GitHub when somebody updates it. While `OS` stays the same the files do too, so a new version alone restarts no device. A model that is new in `device` is added.

The key is the secret `IGOR_OS_KEY` in the environment `igor-os` (Settings, Environments), which only `main` can use. A pull request signs with a key made on the spot, to
see that it works, and publishes nothing. `tools/sign` refuses a key that devices do not know. **Keep a copy of the key somewhere else:** GitHub does not give it back, and
without it every device has to be installed by hand again. Whoever can change `main` can sign for every device, so keep that to people you trust with them.

To try an update first, `tools/virtual.py` does it on an emulated device, from any older release.

A Vizio XR6M10 is not in the list and has to be built on a computer: its start-up system holds the maker's software for the radio, and each tablet's own calibration. Who builds
Igor for it signs the file with a key of their own (`IGOR_SIGN`, see `tools/build`) and sends it with **Install a file you built** in Igor Hub, under **About**.

Never commit a built file to a branch to get it into a release.
