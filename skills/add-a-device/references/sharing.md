# Sharing it

1. Write `README.md` for somebody who has never done this: a photo, what works, what does not, what is erased,
   the way back, the steps. Say who tried it and when.
2. Take the photos with an empty dashboard. Remove their hidden details (`exiftool -all= photo.jpg`), or take a
   picture of the picture.
3. Run the check. It looks for addresses, names, keys and the maker's files, and says where, not what:

   ```
   go run ./cmd/igorcheck devices/<id>
   ```

   It cannot know everything. Read the folder yourself too: room names, camera pictures, names of children.
4. **Show the owner exactly what would be sent, and wait for a yes.**
5. A new branch, one commit, a pull request: the device in the title, the test results in the text.

A new device is `experimental`. It becomes `supported` when a second person with the same model confirms it.

What holds for the chip and not just the device goes into `chips/<chip>/notes.md`. That is what makes the next
one easy.
