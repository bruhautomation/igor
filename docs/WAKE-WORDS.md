# Wake words of your own

Your devices record you saying a phrase, a PC in your house learns it, and all your devices listen for it. No cloud is
involved.

## 1. Choose the phrase

Three or four syllables work best, and the more unusual the better: *Hey Igor* is easy to tell from other talk, *Okay* is
not. In Home Assistant, open **Igor**, **Wake words**, write the phrase and press **Add**.

## 2. Record it

Press **Record**, choose a device and how often, and press **Start recording**. After each chime, say the phrase once. The
device shows and sounds every recording, and somebody standing at it can stop it.

- Everybody who will use it should record some. Children's voices most of all: the computer voices are adults'.
- Record from near and from across the room, calmly and in a hurry, and on more than one device.
- About twenty in all are a good start. Every fifth is kept from the training, to try the result on.
- **Record other talk** takes twelve seconds of anything but the phrase. It teaches the model what to ignore.

You can also train without any recordings, on computer voices alone. That is how *Hey Igor* was made. Real voices make it better.

## 3. Train it

This needs a PC with Linux, or Windows with WSL, about 60 GB of space, and
[wakesmith](https://github.com/HuskerMinion/wakesmith) installed as its own page describes. A graphics card from NVIDIA
makes it much faster. On such a PC, get OpenIgor's source and leave the line running that the **Wake words** page shows
under **Training computer**:

```
python3 tools/trainer.py http://<your Home Assistant>:8098 <the key>
```

WSL often cannot find names that end in `.local`. Use the numbers of the address then, like `http://192.168.1.10:8098`.

Press **Train**. The page shows how far it is. With an RTX 2070 SUPER, *Hey Igor* took a little over two hours: 20 minutes
for the voices, 67 to check them, 35 for the training. The next training of the same phrase skips the first two.

When it is done, every device gets the model within a minute, and the page says how many of your recordings it hears. Most of
those were used to train it, so the real test is to say the phrase in your rooms. Then
choose the phrase under **Settings**, **Voice**, **Wake word**.

`--quick` makes a simpler model, to try a phrase out before the long training. That took 14 minutes on the same computer.

## A model from elsewhere

**Add a model file** takes any wake word made for microWakeWord: choose its `.tflite` and its `.json` together.

## What to know

- wakesmith's license, and the data it learns from, allow personal, non-commercial use only. So do the models it makes.
- The recordings are kept by the app in Home Assistant, and on the PC in `~/.local/share/openigor-trainer`.
- The key lets a computer on your network fetch the recordings of a phrase while its training was asked for, and hand in a
  model. Keep it to yourself.
