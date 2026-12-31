# MediaTek MT6765 (Helio P22, P22T, MT8768)

Igor runs on one tablet with this chip, since 31 December 2026. Going back was only rehearsed in the emulator.

- One of each partition, no halves. The start-up image has version 2, with the device tree inside. An older kernel image without one does
  not start.
- **A start-up system begins in `recovery` and ends in `boot`**, with the kernel and device tree of the unit's own `boot`. `para`, which
  others call `misc`, tells the bootloader to start from recovery. After an ordinary start `boot` is closed (*Operation not
  permitted*) and `recovery` is open; started from recovery, both are open. So a new one is tried from `recovery`, and copied to `boot`
  when it has proved itself. The last word of `/proc/device-tree/chosen/atag,boot` says which start it was: 0 ordinary, 2 recovery.
- **Only an ordinary start wakes the processor that reads the sensors.** Its log in `expdb` says *DISABLE SCP* otherwise, and the
  sensors then read zero.
- Each sensor is switched on in `/sys/class/sensor`, with its number: 0 motion, 4 light, 7 proximity. First `accbatch`, `alsbatch`,
  `psbatch`: `<number>,0,<nanoseconds>,0`. Then `alsactive`, `psactive`: `<number>,1`. `accactive` wants a plain `1`. A wrong number is
  taken without a word. The values are in hexadecimal in `/sys/bus/platform/drivers`: `gsensor/sensordata` (9807 is 1 g), `als_ps/als`, `als_ps/ps`.
- **On a 64-bit system the radio's driver wants its request numbers with a size of 8** for an address, and answers *invalid argument*
  to the ones with 4. The first byte of the address in its software's header is a count. Taken as part of the address, everything lands a
  few bytes off, and the radio says *connsys clock check fail*.
- `mdev` gives `/dev/stpbt` to root after the driver has made it, so its owner is in `mdev.conf`.
- The microphone takes no request that leaves the size of the buffer or the period open.
- USB: leave `cmode` of the controller as it is. With 2 the connection drops.
- The cameras only answer with their clock on: `KDIMGSENSORIOC_X_SET_MCLK_PLL` first, then the search. Places count from 0.
- **Cameras.** The kernel's part ends at the sensor; a program sets up the receiver through `/dev/camera-isp`, and Igor's `mediatek`
  camera driver does. Connector 0 ends at SENINF 1 (a second half at 2), connector 1 at 3 and connector 2 at 5, which the device tree does
  not list. The kernel switches all their clocks on. Which one a sensor uses shows in SENINF's lane states (`0xa28`, `0xa2c`), and in the
  size CAMSV measures (`0x538`). Some sensors' clock never rests: set the receiver up first and then start the sensor, or it is not seen.
- CAMSV here is not like the one of the MT8365 in every number: ten bits packed are `1` in `PAK` (`0x4c`), and `2` is twelve. One point
  at a time is right for up to 1632 x 1224 at 30 pictures a second. At 3264 x 2448 lines are lost, and two at a time gave half the lines.
- Set the address translation of the camera's writers on before the first picture (`ISP_LARB_MMU_CTL`, request 36, larb 3). Without it a
  wrong address would write anywhere in memory.
- `test_pattern: true` has the sensor send its own bars. Find the way with that: nobody is photographed, and an error shows at once.
  The order of the colors can be another one in a real picture: the two of the four points that are most alike are the greens.
- A back camera's lens can have a motor of its own, `/dev/MAINAF`. The kernel has drivers for many and cannot tell which one is there. The
  maker's `libcameracustom.so` pairs the sensor's number with the motor's: an S5K4H7 (`0x487b`) with a GT9768 on this tablet.
- The speakers' amplifier can hang on the codec's headphone output. `MTK_AUDIO_SPEAKER_PATH` in the maker's `AudioParamOptions.xml` says so
  (`int_hp_buf`): then `Audio_Amp_L_Switch` and `Audio_Amp_R_Switch` have to be on besides the amplifier's own switch.
- The maker's 4.9 kernel cannot unpack xz, so the start-up system is gzip. It has no devtmpfs, squashfs or namespaces, and its own
  Bluetooth is not built in.
- The screen is a framebuffer, `/dev/fb0`. Its light is in `/sys/class/leds/lcd-backlight`, not in `backlight`.
- Wi-Fi and Bluetooth are modules on the `vendor` partition. The order counts: `wmt_drv`, then the chip has to be told what it is, then
  `wmt_chrdev_wifi`, `wlan_drv_gen4m` and `bt_drv`. `igorstart radio` does that, and answers the driver when it asks for its patches.
- The calibration is a file on `nvdata`, `APCFG/APRDEB/WIFI`, given to the driver before it is switched on. Without it the
  radio has no address of its own.
- `/proc/last_kmsg` and the `expdb` partition hold what was said before a crash.
- The battery's percentage is counted by a program of the maker's. Without it the kernel says 0, and Igor estimates from the volts.
- From a computer's USB port it takes 500 mA, less than the tablet uses with its screen on: there the battery slowly runs down.
- Charging can be stopped through `/proc/mtk_battery_cmd/current_cmd`. Igor does not use it yet.

Read: [the kernel source](https://github.com/redzrush101/tb-x606f-kernel), [a port of Ubuntu
Touch](https://github.com/stevenrezzonico/ubuntu-touch-lenovo-tb-x606f) and [TWRP's
files](https://github.com/Yahoo-Mike/recovery_device_lenovo_X606FA) for Lenovo's tablet with this chip.
