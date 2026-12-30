# Vizio XR6M10: what was learned

What holds for the chip is in [chips/msm8916/notes.md](../../chips/msm8916/notes.md).

- **Battery:** the maker allows 1440 mA. 720 is used: 360 does not cover the running tablet, and nothing is left
  to charge with.
- **Storage:** one of two units was past its rated life when it was taken out of the drawer.
- **Motion sensor:** its driver fails one step at most starts and then gives up for good. `setup` lets go of it
  and takes it again, and keeps it awake.
- **Light sensor:** an APDS9930, though the maker's files call it something else.
- **Headphone socket:** it sends "volume down" at every start. It is not among the buttons for that reason.
- **Vibration motor:** under 40 ms nothing is felt.
- **Speakers:** they hang on the headphone outputs, through an amplifier that one pin switches on.
- **Screen:** the panel is upright, 720 by 1280.
- **Processor:** at its lowest speed swipes are not smooth. It is raised while a finger is on the glass.
- **Live video:** asking the decoder for exactly the size that is drawn matters. One pixel off, and each picture
  is scaled again, at ten times the cost.
