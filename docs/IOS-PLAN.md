# iPhone and iPad: the plan

Nothing of this is built. It says what Apple's systems allow, and what an app could be because of it. The Android
app came first because Android allows more.

**In short:** an iPad on the wall, with OpenIgor always in front, can do nearly everything. An app in the
background, or a phone in a pocket, cannot be a dependable voice assistant. Build it for the wall.

## What Apple allows

| | |
|---|---|
| **Running our program** | Not as a program of its own: an app may not start others. The Go code has to be built as a library inside the app. That needs a Mac with Xcode |
| **Listening while in front** | Yes, after the person agrees. An orange dot shows it, always |
| **Listening in the background** | Only if it began in front and never stops. When a call, Siri or another app takes the microphone, the app [may not start it again](https://developer.apple.com/documentation/coreaudiotypes/avaudiosession/errorcode/cannotstartrecording) from the background. Not dependable |
| **Keeping the screen on** | Yes, while in front |
| **Brightness** | Yes. The light sensor, no: night mode goes by the clock, the sun or Home Assistant |
| **Volume** | An app cannot set the system's. Ours would be a part of it, and the buttons stay Apple's |
| **Battery** | Its level, and whether it charges. Not its temperature, and charging cannot be stopped |
| **Being found by Home Assistant** | Yes, through the system's own Bonjour, once the person allows the [local network](https://developer.apple.com/documentation/technotes/tn3179-understanding-local-network-privacy). The library we use elsewhere sends multicast itself, which needs a permit from Apple, so this part must be written anew |
| **Starting after a restart** | No, except in Single App Mode |

## Staying in front

- **Guided Access** is on every iPhone and iPad: the person turns it on with three presses of a button. It is
  [gone after a restart](https://support.apple.com/guide/ipad/lock-ipad-to-one-app-with-guided-access-ipada16d1374/ipados).
- **Single App Mode** comes back after a restart. It needs a *supervised* device: erased once and set up with a Mac
  or a management service.
- An app may [lock itself](https://developer.apple.com/videos/play/wwdc2022/10152/) in front, but only on a supervised
  device that allows it.

We would explain Guided Access in the app and describe Single App Mode in the documents.

## The battery

Some iPads have [a limit of 80%](https://support.apple.com/guide/ipad/set-a-charge-limit-ipadb3190c30/ipados) in their own
settings. For the others the smart plug automation of the Android app works as it is: it needs only the battery level.

## Signing and handing out

| | Cost | For whom |
|---|---|---|
| Built by yourself with a free Apple account | Nothing | Up to 3 devices, and it [stops after 7 days](https://developer.apple.com/support/compare-memberships/). Good for trying only |
| Built by yourself with a paid account | $99 a year | Your own devices, to be renewed about once a year |
| TestFlight | The same account | People you invite. A version lasts 90 days (to be checked with Apple) |
| App Store | The same account | Everybody. Apple reviews it, and will ask why the microphone is always on |

There is no file to download and install, as on Android. The *Hey Igor* model is for personal use only, so an app in
the store needs another wake word, or one that the owner trains.

## How it would be made

1. **Try the hard part first,** a few days: the Go program as a library in an empty app on one iPad, with sound in and
   out for a day. If echo and memory hold up, go on.
2. **The hardware,** as on Android: the same list of things in `internal/hw`, done in Swift. The library is called directly,
   since there is no second program to talk to. The picture, the settings and the pages stay as they are.
3. **What differs:** Bonjour, volume, no light sensor, and what happens when the microphone is taken away: say so on the
   screen, and listen again as soon as the app is in front.
4. **Settings:** the page *This app* with what fits, the text about the battery, and a guide to Guided Access.
5. **Test** on an old iPad and a new one, for a week each. Then decide between TestFlight and the store.

**Needed before the start:** a Mac, an iPad to test with, and the paid Apple account. The last two rows of the table are the
owner's decision, since the app then carries their name.
