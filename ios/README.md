# The app for iPad and iPhone

One app for both. It makes the device an OpenIgor device for as long as the app is in front, and leaves the device
as it is. The program is the same as everywhere else, and Apple's system does the hardware for it.

> **A beginning. Xcode builds it, and its panel opens in the simulators of an iPad and an iPhone. It has not run on a real
> one yet.** What was tested, and what was not, is in the table below.

## What it is made of

| Folder | What is in it |
|---|---|
| `Core` | The four lines to the program, the picture's memory, and the buffers of the sound. Needs nothing of Apple's |
| `App` | The screen, fingers, sound, sensors, Bonjour, and the first page. Needs Apple's |
| `test` | A pretend iPad, to try `Core` with the real program on Linux |

An app may not start other programs on Apple's systems. So the program is built as a library
(`cmd/igord/library.go`) and runs inside the app. The two talk in the same way as on Android, which is described
in `internal/hw/helper/helper.go`.

## Build it

On a Mac with Xcode 16 or later and [Go](https://go.dev/dl): open `OpenIgor.xcodeproj`, choose your team under
Signing & Capabilities, give the app an identifier of your own, and press Run. Xcode builds the program too.
The oldest system it is for is iPadOS and iOS 15.

For the simulator, without signing:

```
xcodebuild -project ios/OpenIgor.xcodeproj -target OpenIgor -configuration Debug -sdk iphonesimulator ARCHS=$(uname -m) SYMROOT=$PWD/out/ios build
```

`.github/workflows/ios.yml` does the same on GitHub's Macs, opens the panel in the simulators of an iPad and an
iPhone, and keeps pictures of it.

On Linux, or in WSL, with Go, a C compiler and [Swift](https://www.swift.org/install), this tries what can be tried there:

```
tools/ios-test
```

## Using it

1. Open the app. Its first page asks for the microphone and says how to keep the app in front.
2. Press **Open the panel**, and let the app find devices on the local network.
3. Add the device in Home Assistant, as any other.

To come back to the first page, hold the app's icon and choose *Permissions*.

**On a wall,** use Guided Access: Settings, Accessibility, Guided Access. Then open the panel and press the top or side
button three times. After a restart of the device, both have to be done again.

## What Apple does not allow

- **Working in the background.** The app listens, plays and answers only in front. When it is left, it ends in good order.
- **Hiding the orange dot.** The system shows it while an app listens.
- **Starting after a restart,** except in Single App Mode, which needs a supervised device.
- **Stopping the charging.** Some iPads have a limit of 80% in their own settings. For others, the smart plug that the
  OpenIgor app in Home Assistant can set up works as on Android.
- **The light sensor, the battery's voltage and temperature, the Wi-Fi's strength.** An app is not told.
- **The device's volume, and its buttons.** OpenIgor's volume is a share of the device's own.
- **Turning the screen off.** It becomes black and as dark as it can be, and a touch wakes it.

## What was tested

| | |
|---|---|
| The program as a library: starts, begins anew after the line is lost, stops, starts again, and leaves nothing open | Tested on Linux |
| `Core` with the program: the picture, a swipe, sound with its times, the pace of the microphone, its names on the network | Tested on Linux |
| The app for a device and for the simulator, with Xcode 26.6 | Builds, unsigned for a device |
| The first page and the clock, in the simulators of an iPad Pro 13" and an iPhone | Opens, looks right, and its web page answers |
| Touch, sound, microphone, sensors and Bonjour in `App` | **Compiled, not tested** |
| A real iPad or iPhone, and a real Home Assistant | **Not tested** |
| Echo, how well it hears, memory and battery over days | Not tested |
