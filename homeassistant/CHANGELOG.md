# Changes

## 0.9.7

### Devices

- **A tablet shows its battery** in the corner of the home screen: as an icon, a percentage or both, or only when it runs low. Choose it under
  **Power** in the settings.
- **Restart and Power off are in the settings**, on the new **Power** page, with the battery's level. Both ask once more before they do it. They are
  on the device's web page too, and a button or a swipe can open the page. Power off is there on devices with a battery.
- **Every button has the same press sound.** Each sound theme had several recordings of a press, and every button got one of them, some much
  louder than others. Now there is one for each theme, equally loud on every button. The same goes for the press sounds you choose yourself.
- **Light sliders on a panel are dynamic.** A quick slide goes in steps of 10%, an unhurried one in 5%, and a slow one goes 1% at a time, with more
  room for each. Below 10% it is always 1%. Under **Panels**, any slider, dial, blind or player can be dynamic or have fixed steps, and
  **Gestures** has the choice for the whole screen.
- A slider for several speakers or fans at once no longer jumps to 100%.
- Unplug a tablet before you power it off: on the cable it starts again by itself.
- **Restart** restarts the whole device. It used to restart only Igor. This and Power off need the system under Igor of this version too. Until a
  device has that, Restart does what it did, and Power off is not there. Right after an update, Restart first waits up to a minute and a half for
  the update to settle.

## 0.9.6

### Devices

- **The intercom no longer breaks up.** Two to fourteen times a second a piece of the voice came too late and was left out. A device now
  waits as long as your Wi-Fi needs, usually less than a tenth of a second, and a missing piece fades instead of clicking.
- **A voice stays loud.** One loud noise near a microphone could turn everybody down for the rest of the call and the calls after it, and a
  long vowel could be taken for an echo, which cut the voice to a quarter. Neither happens any more.
- **Rooms near each other hear each other well.** A device that heard a little of you through an open door played the call very quietly, or
  took the line away from you. Now the device that hears you best has it. In one room, two devices are still quieter, so that they do not howl.
- To speak while the other end is speaking you have to speak up a little. When they pause, you can simply talk.
- Both ends need this version.

## 0.9.5

### Devices

- **The intercom is as loud as a reply.** A voice went out the way the microphone took it, which is several times too quiet for a speaker. Now it
  is made louder, more for somebody across the room than for somebody close by, and neither the room's noise nor a shout is. Two
  devices that hear a little of each other through an open door no longer play each other almost silently. Both ends need this version.
- **The home page makes no sounds.** The date, the weather and the events light up under your finger instead, so you see that they open something.
- **A slider sounds as you take hold of it and as you let go**, like a key, and is silent on the way.
- **A swipe that begins slowly on a button is silent too.** A button that you keep pressed is heard a little later for it.
- **Next photo and Photo before react at once.** A device keeps the next three photos ready and the last two, and every press counts, up to
  four in a row. Before, only one photo was ready, and presses were lost while the next one loaded.
- **A room's panel is one dot** at the bottom of the screen, however many pages it has.

## 0.9.4

### Devices

- **A short, natural swipe turns the page.** Pages often sprang back, because a slow screen took a quick finger for a slow one, and a slow one had
  to drag the page past the middle. Now a flick is enough, however short, or a fifth of the way without haste. A swipe may go in a curve, and
  you can swipe again while the page still moves. The panel at the top opens and closes as easily.
- **A swipe no longer sounds like a button.** One that began on a button clicked as the finger came down. Now a button is heard once it is
  clear that you press it: as you let go, or a moment after you hold it.
- **Sliders are silent.** The ticks under a moving slider or knob are gone, on the panels and at the top of the screen, and so is the choice
  for them. The volume still says how loud it is, once, as you let go. A device that can vibrate lets you feel every tenth of the way.

## 0.9.3

### Devices

- **Igor has a sound of its own when a device starts**: two beats of a heart, then two notes with the rhythm of its name. A device with a
  screen plays it with the start picture, in which the word now appears on the second note. A speaker plays it when it is ready to
  answer. Choose another under Sounds, "When it starts", or none. In night mode a device starts without a sound.
- **The ring starts with a heartbeat.** Each beat sends light from the front round both sides, farther and farther while the device gets ready.
  Then two lights race round to the back, meet on the last note and light the whole ring, which closes again like an eye.
- **The green of the ring is a little deeper.**
- This changes the system under Igor on the Echo Dot and the Echo of the 2nd generation, so those restart once and need a few minutes. Leave
  them plugged in.

## 0.9.2

### Devices

- **A button on the screen always sounds the same.** Each press took the next of several recordings, so pressing one button again and again
  changed its sound. Now every button has one of them and keeps it. Buttons beside each other can still differ a little, as on a keyboard, and
  a tab sounds the same on every page.
- A chart, thermostats or cameras with nothing chosen for them stay empty instead of stopping the screen.

## 0.9.1

### Devices

- **Setup over your phone and the reset by hand reach the Echo Dot and the Echo of the 2nd generation.** 0.9.0 did not bring them the part
  that does it, and could not have opened a network on them. This update changes the system under Igor, so the Echo restarts once and needs a
  few minutes. Leave it plugged in.
- **The Voice Preview Edition has the sound themes.** It follows the theme of the house, and you can choose another theme for each sound.
  Turning its dial and moving its microphone switch make a sound now. It cannot play sounds you added yourself.
- **The Lenovo Tab M10 FHD Plus keeps its speakers and microphone.** 0.9.0 lacked what they need. Both of its cameras work too: choose one
  under Camera.
- **A slider sounds like something that slides.** It clicked once for each tenth of the way, like a few presses of a button. Now light ticks run
  into each other, in every theme, and the sliders for brightness and volume at the top of the screen have them too. The choice for it is
  now called "When you move a slider".
- **Swipes are silent**, unless you choose a sound under "When you swipe". Those are far quieter than before.
- The start picture says "It’s alive!", with the exclamation mark it was missing.

## 0.9.0

### App

- **An update says what it brings.** Home Assistant's update window shows it in a sentence or two, with a link to the whole list. Until now
  it was empty.
- A firmware file you choose yourself for a Voice Preview Edition is taken now. Sent through Home Assistant, it was always refused.

### Devices

- **Setup over your phone.** A device without a Wi-Fi network opens one of its own, named after itself. Join it with your phone, and a
  page asks for yours. The same happens in a new house: it looks for the network it knows for three minutes, then opens its own.
- **Factory reset by hand.** Hold both volume buttons for twelve seconds. A countdown shows on the screen or the ring; let go to stop
  it. Everything is erased, and the device starts as if it were new.
  It is also on the screen under Settings, About, and on the page a device shows in a browser. On a Voice Preview Edition, hold its
  middle button for fifteen seconds.
- **The Voice Preview Edition is heard every time.** After a start it spoke its first reply, and was silent for every one after that.
- **The Voice Preview Edition takes updates over the network.** It refused all of them.
- **New devices have names of their own**, such as "Echo Dot 4F2A", instead of all being called Igor. Yours keep theirs.

## 0.8.1

### Devices

- **An Echo with a ring of lights shows Igor's own start.** The ring fills in the color you chose for Igor, lights up once when it is
  ready, and goes dark. This is for the Echo Dot and the Echo of the 2nd generation.
- **Amazon's blue flashes at the start are gone** on both. The first start after the update still has them: unplug the Echo and plug it in
  again once. The steady blue of the first seconds stays: it belongs to the part of the Echo that Igor never touches.
- This update changes the system under Igor, so the Echo restarts once and needs a few minutes. Leave it plugged in. If the new system
  does not run, the one before comes back by itself.

## 0.8.0

### App

- **Sound themes.** The page **Sounds** begins with one choice that sets everything you hear: Mechanical, Felt piano, Wood, Kalimba, Chimes
  or Soft. Press the triangle to hear a little of each, in your browser or on a device.
- Below it, every sound follows the theme until you choose something else for it: the same moment from another theme, one of the sounds there
  were before, or a file of your own.

### Devices

- **Sounds that belong together.** A theme is one instrument in one key: what you hear when it starts to listen, when a timer ends and when
  the intercom rings are now parts of one family, and equally loud.
- **A press, a slider and a swipe no longer sound the same.** A press is a key. A slider or a knob has light notches. A swipe, such as
  turning a page, is a soft brush, or nothing if you choose so.
- What you had chosen yourself stays. What you had left alone now follows the theme, which is Mechanical at first.
- The chime before an announcement is the theme's too. Home Assistant's own is still there to choose.

## 0.7.1

### App

- **The page Sensors shows Bluetooth and the headphone jack**: how many Bluetooth devices each one hears, and whether something is plugged
  in. They were left out.

### Devices

- **A new tablet is prepared: the Lenovo Tab M10 FHD Plus (TB-X606F).** Installing and going back were rehearsed on an emulated one. Nobody
  has started Igor on a real one yet.

## 0.7.0

### App

- **A page Bluetooth** in the settings, for the devices that have it. It needs nothing to be set up.

### Devices

- **Bluetooth for Home Assistant.** Thermometers, plant sensors, locks and other Bluetooth devices near an Echo or a tablet now reach Home
  Assistant through it. Home Assistant finds these Bluetooth proxies by itself.
- **Music from a phone.** Turn on "Let a phone pair", and choose the device in your phone's Bluetooth settings. The phone's volume buttons
  work, and the screen shows the song. New phones can only pair while that is on, for three minutes at most.
- **The light sensor of the Echo Dot of the 2nd generation works**, so its ring can be darker at night by itself.
- **The headphone jack of the Echo Dot of the 2nd generation** plays instead of the speaker when something is plugged in. Nobody has
  listened to that yet: please say how it sounds.

## 0.6.0

### App

- **Every sound is yours to choose.** The new page **Sounds** has a line for each moment in which a device makes one. Hear them all in your
  browser, or on the device itself.
- **Your own sounds.** Add an MP3, a WAV or another sound file, and choose it for anything: a touch, the start of listening, a timer, the
  doorbell of the intercom. Every device gets it.

### Devices

- **Touch sounds are recordings of real keys now**, and you hear the key go down and come up again with your finger. There are ten:
  clicky, tactile, thock, creamy, smooth, buckling spring, typewriter, laptop, push button and toggle switch. The release can be another one, or silent.
- **New sounds** for listening, errors, timers, the intercom and the microphone switch, with some thirty short ones and sixteen for timers and
  calls to choose from, or none.
- **More moments can have a sound:** when the volume changes, before an announcement, when a message shows, when the battery is low, and when Home
  Assistant is gone and back.

## 0.5.2

### App

- **A firmware file for the Voice Preview Edition** is sent with the checksum the device asks for. Without it, the device refused every file.

### Devices

- **The Voice Preview Edition answers to its wake word.** It recognized the word and then ended the request at once, so only the button worked.
- **Its ring shows what it is doing**, and turns red while the microphones are off. Before, it stayed white all the time.

## 0.5.1

### App

- **One version for each device, and one button.** There is no more telling Igor from its firmware: a device has a version, and **Update**
  brings everything it needs. **Update ready** shows only when something is new for that device, not each time this app has a new version.
- **See what differs from the house settings.** A device that is set differently says so on one line. Click it for the
  settings, what they are on the device and what they are for the house. **Use house settings** sets them right away, and **Undo** takes that back.
- **House settings begin with what Igor would choose**, so there is nothing to fill in first. They are the first entry in the list of devices, and you
  change them on the same pages as a device. What you had set for the house stays.
- What depends on the place is no house setting unless you make it one: the volume, a microphone that is off, the camera, and
  where photos, calendars and the weather come from.

## 0.5.0

### App

- **No more encryption keys to type.** **Add** also works for a device that was in Home Assistant before and whose key is lost. The
  device lets go of its old key by itself, or once you type the code on its screen or hold a button on it. Its settings stay.
- **No more signing in.** Photos, calendars and the weather come through this app as soon as a device is added. A device you signed in
  by hand goes on as before.
- **Encryption key** under **About** shows a device's key, should you want a copy.

### Devices

- **A first version for the Home Assistant Voice Preview Edition.** It can be set up and changed like the others, but it is not ready for
  daily use: only its button starts a request, not the wake word, and its ring stays white. 0.5.2 mends both.
- **Forget Home Assistant** is new on each device: on its screen under **Settings**, **About**, and on its own web page.

## 0.4.3

### App

- **A device is listed once.** One that is also a player in Music Assistant showed up a second time, as a device that does not answer.

## 0.4.2

### App

- **What's new** shows the news. In 0.4.1 it said that they could not be read.

## 0.4.1

### App

- **The version is in the header.** Click it for what is new, and for the version on every device. You can choose to see only
  what is new in the app or on the devices.

## 0.4.0

### Devices

- **The intercom no longer howls or sends its own chime back.** Devices take turns, wait for the chime, and get quieter when they hear
  each other in the same room. Speak after the tone. All devices need this version for it.
- **New touch sounds, like the keys of a keyboard:** Clicky, Tactile, Thock, Laptop and Typewriter.
- **Live video:** changing to another camera just as the first one failed could leave the new one without video for five minutes. Fixed.
- **Eight styles for the home screen**, from a big clock to today's plan or the whole week, with or without weather and events. See
  **Style** under **Home screen**; it stays as it was until you choose. **Next events** is there now too.
- **Touch the date on the home screen** to open the calendar, also when it has no page of its own.
- **Taps mean the same everywhere.** What one, two, three or four fingers do under **Gestures** now also holds on the screensaver and
  at night, and every touch wakes the screen. The two settings for touching the screensaver are gone. A tap on the screensaver is
  a tap on the clock, so with **Tap** at Talk it listens; choose Nothing there to only wake it.
- **Slide several fingers for the volume or the brightness.** For two, three and four fingers, and for each line, up and down or
  left and right, choose a slide that the value follows, or a swipe with an action each way. Swipes you set stay as they are.
- **Sliders and knobs can go in steps** of 5, 10, 20, 25 or 50 percent, for lights, blinds and volumes, and for louder and quieter.
  **Sliders and knobs go in steps of** under **Gestures** is for a whole screen, and each part of a panel can have its own.
- **Igor is a whole system of its own on every device.** An Echo no longer needs anybody else's software underneath: Igor starts it, joins the
  Wi-Fi, updates itself and goes back when a version does not run. Nothing of what was on it before stays.
- **Installing takes one sentence or one command.** Tell Claude Code *"install Igor on the device I plugged in"*, or run
  `python install.py`. There are ready images for the Echo Dot, the Echo and the Echo Show 8 now, so nobody has to build one.

## 0.3.19

### App

- **Update** and **Update all** work again. They did nothing in 0.3.16 to 0.3.18.

## 0.3.18

### Devices

- **The listening displays move with your voice**, all four of them, also on devices with quiet microphones. Each flares up when it
  begins to listen, breathes until you speak, follows your voice, and has a light that runs while it thinks. A light ring that
  follows the voice does it better too.
- **Echo Show 8**: the lower half of the volume is louder, so that beeps can be heard there. Full volume is what it was.

## 0.3.17

### Devices

- **Echo Show 8**: beeps are whole again. Its amplifier needs a moment each time sound begins, and the start of every beep, or all of
  a short one, was lost in it. The speaker now stays ready. When sound comes late, there is a short gap and not a long one, and
  **About** says how often that happened.

## 0.3.16

### App

- **Search** at the top of this page finds settings by what they are called or what they do, and you change them right there. It
  finds devices, panels and wake words too. Press **/** to start.
- **House settings**: click the small house beside a setting, and every device should be set like that. Devices that differ get
  a mark in the list, and **Use house settings** brings one back.
- **Compare and match** is called **Compare settings** now, and is below the list of devices.

### Devices

- **Home Assistant's calendars on the screens**: choose which ones under **Calendar**. They get a page of their own, one swipe
  from the clock, with the month, the week and what is coming up. They can also be the screensaver, a line on any other
  screensaver, and the next events on the home screen. The device has to be signed in to Home Assistant.

## 0.3.15

### App

- **Compare and match** shows where a device is set differently from the others, or from one of them, and takes over what you
  tick. A new device gets the settings of your other ones this way.
- **Signing in from this page**: a screen that has no photos and no weather yet has a **Sign in** button here. The device's code is
  not needed for it any more.
- The box for saved sets is gone.

### Devices

- **When something comes close**, for tablets that can tell: wake the screen, listen, or show the clock, the room page or the quick
  panel. It is under **Screensaver**, does nothing until you choose, and Home Assistant gets it as a sensor.
- **Aurora and Stars at night** have a speed and an intensity of their own, under **Night**.
- **Night mode when the room is dark** can wait for 0 lux, no light at all. The slider now says “at most”.
- **Echo, 2nd generation (2017)**: Igor runs on it.

## 0.3.13

### App

- Installing a system file on an Echo says when it is done, where it went on saying “Starting the new version…”.

## 0.3.12

### Devices

- **Gestures with more fingers**: tap with two, three or four, and swipe three up, down, left or right. They do nothing until
  you choose what, under **Gestures**.

## 0.3.11

### Devices

- **Name and room can be changed on the device itself**: tap them under **About** and a keyboard comes up. Rooms Home Assistant
  has are there to choose. Home Assistant gets both when the device is signed in to it.
- **Sensors shows only what is measured.** The settings that go by it are where they belong: under Night, Display, Buttons and
  Battery, and Sensors says which.
- **Night mode when the room is dark** reacts at once when both waits are at their lowest, where it took up to 5 seconds, and
  the waits have 1, 2 and 3 seconds too.

## 0.3.10

### Devices

- **Five sounds for a touch**: Click, Soft, Wood, Drop and Glass, under **Sound and touch**. You hear each one when you choose it.
- **Night mode when the room is dark**: how long it has to stay dark, and how long bright, are two sliders now, from at once to
  30 minutes.

## 0.3.9

### App

- The page that asks for a device's code no longer says null.

## 0.3.8

### App

- The logo and the names say Igor. OpenIgor is still the name of the project.
- Buttons, colors and sliders no longer cover the names of the settings in narrow windows.

### Devices

- **Sliders for the speed and the intensity** of the aurora and the stars. Still keeps them where they are.
- A new startup screen: the i of the logo walks in.
- **Signing a device in to Home Assistant works from another network too**, also where addresses are not from the private
  ranges. The page then uses the device's address as a nip.io name for the way back.
- **The Echo Show 8's camera** can be used: turn it on under **Camera**, and see its picture there or in Home Assistant. It is
  off until you do, on only while somebody looks, and the screen shows a small camera then. Turning the microphone off
  turns the camera off too. The Echo needs a new system for it, not only a new program.

## 0.3.7

### App

- The list of devices can be sorted by room, name, model or status. By status puts those that cannot be reached first, then
  those with an update waiting. Your browser remembers the choice.

## 0.3.6

### App

- The program for the training computer says so when it cannot find the address.

### Devices

- A device tells Home Assistant only the address it can be reached at. The Echo Show also told that of its USB cable, and Home
  Assistant lost it.
- **Echo Show 8, 2nd generation** can be installed. Touch and buttons were not checked yet.

## 0.3.5

### App

- **Wake words** is a new page: record a phrase of your own on your devices, train it on a PC at home, and every device gets
  it. A finished model from elsewhere can be added too. [How it works](https://github.com/bruhautomation/openigor/blob/main/docs/WAKE-WORDS.md).

### Devices

- A microphone that was turned off stays off when the device starts again.
- Every device has the right time zone from Home Assistant, also one that is not signed in for photos.
- **Echo Show 8, 2nd generation**: its screen, sound and light sensor work in a first try. Installing it is still being tested.

## 0.3.4

### App

- The weather and the photo folder are chosen from what Home Assistant has, and no longer typed.

### Devices

- **Listening display** on the Voice page: a glowing edge, waves, an orb, or the bars. All of them move with the voice, and
  the preview shows them listening, thinking and answering.
- **Voice agent** for each wake word, chosen from the assistants that Home Assistant has. **When you stop talking** says how
  long it waits before it answers.

## 0.3.3

### App

- **Sensors** is a new page: everything a device measures, live, with the settings that use it.
- **Every setting is explained**: point at the small **i** beside it, or tap it. Each page says what it is for.
- **Previews are much larger**, and a click shows them at full size. **On the screen now** is one of them.
- Sliders for times go in single minutes to 10, then by 5 to an hour, then by 10 to 3 hours, and say **Never** where
  that is what 0 means.
- **About** has a device's name, room, version and updates in one place. The pencil is gone.
- A logo.

### Devices

- **Night mode when the room is dark** now says what that means. Set how dark is dark, see the light in the room beside it,
  and how long it must stay so. The **Night** page tells what will change.
- **Screen rotation** takes the place of *Which way up*: automatic, or fixed in landscape or portrait.
- The Wi-Fi strength of an Echo Dot was shown as a wrong number.

## 0.3.2

### Devices

- **Two photos together** now looks ahead for a photo that goes with the one on show, so two landscape photos are
  stacked on an upright screen, and two portrait ones stand side by side on a wide one, much more often. Wide 16:9
  photos count too.
- **Which photos** is new: all, only those that match the way the screen is turned, only landscape, or only portrait.
- A device that freezes starts again by itself after a few minutes.

## 0.3.1

### App

- The page opens faster when one of the devices is off.

### Devices

- A charge limit is only offered where the cable can run the device while charging is paused. On the Vizio remote it
  could not, so 0.3.0 wore the battery instead of sparing it. Its charger holds the battery at about 80% by itself.

## 0.3.0

### App

- **Panels** is new: make the pages your screens show, right here. Start from what is in a room, drag and resize, add
  things by picking them from your home, and see it exactly as the screen draws it. Wide and upright, with undo.
- BRUH Cast is no longer needed for room pages. A layout from it can be pasted in.
- Weather, calendars and music players are new parts of a panel.
- Change one device or many at once. Settings are grouped by the devices that have them, and where the chosen devices
  differ you can set each by itself. This takes the place of *Copy settings from*.
- See what you choose before you apply it: the screensavers, the clock, night, and the ring.
- Give a device its name and room here.
- Update the devices from here, or from Home Assistant's own update page. A version that does not start goes
  back to the one before by itself. This needs 0.3.0 on the device first, once, the way you installed it.
- Works on a phone.
- brAIn can manage the devices and the panels, if you have it.
- The side bar now says **Igor**.

### Devices

- When several devices hear you, only the closest answers.
- Intercom: talk to one device or to all of them, by a button, a swipe, or by voice.
- Night: from sunset, by the clock or by the light in the room, with its own brightness, colors and clock.
- Music Assistant finds each device by itself as a player that keeps time with others. An Echo Dot needs the
  0.3.0 system for this, not only the program.
- What a touch does while the screen rests is yours to choose, for example wake it and listen.
- Push and hold the screen to talk, also during the screensaver. You can give it another job.
- Buttons can do something else during the screensaver, such as turning the pictures.
- Two upright photos side by side on a wide screen.
- Battery care for tablets that stay plugged in: a pause while the battery is warm, and a charge limit where the
  device can run from the cable meanwhile. The Vizio remote cannot, and is held at about 80% by its charger instead.

## 0.2.2

### App

- The app no longer lists itself among the devices.

## 0.2.1

### App

- The page no longer moves about while you change things.
- A speaker without a screen no longer brings along settings for one when you copy from it.

## 0.2.0

### App

- The first version: add devices, change settings on one or many, copy them between devices, save sets, and see the
  light ring before you apply it.
