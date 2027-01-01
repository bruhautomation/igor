// Prints what the firmware makes of a few things, for cmd/igoresp's test to hold against what the program
// for every other device makes of them.
#include "../components/igor/hear.h"
#include "../components/igor/ring.h"

#include <cstdio>
#include <fstream>
#include <iostream>

using namespace esphome::igor;

int main() {
  std::string what;
  while (std::cin >> what) {
    if (what == "ring") {  // the state in a line, then every light in a line
      Shine s;
      int phase, ringing, muted, lost, n;
      double volume, t, level;
      std::cin >> phase >> ringing >> muted >> lost >> s.bright >> s.dim >> s.speed >> volume >> t >> level >> n;
      s.phase = Phase(phase), s.ringing = ringing, s.muted = muted, s.lost = lost;
      auto rgb = [](Rgb &c) {
        for (auto &v : c.c) {
          int x;
          std::cin >> x;
          v = uint8_t(x);
        }
      };
      rgb(s.color);
      for (Style *y : {&s.listen, &s.think, &s.reply, &s.ring, &s.mute, &s.idle}) {
        std::cin >> y->show;
        rgb(y->color);
      }
      Rgb out[64];
      ring_frame(s, volume, t, level, out, n);
      for (int i = 0; i < n; i++)
        printf("%d %d %d ", out[i].c[0], out[i].c[1], out[i].c[2]);
      printf("\n");
    } else if (what == "start") {  // a color, how bright, the seconds since the power came on and since it was ready, how many
      int c[3], n;
      double bright, t, done;
      std::cin >> c[0] >> c[1] >> c[2] >> bright >> t >> done >> n;
      Rgb out[64];
      ring_start(Rgb{{uint8_t(c[0]), uint8_t(c[1]), uint8_t(c[2])}}, bright, t, done, out, n);
      for (int i = 0; i < n; i++)
        printf("%d %d %d ", out[i].c[0], out[i].c[1], out[i].c[2]);
      printf("\n");
    } else if (what == "asked") {
      std::string said, who;
      std::getline(std::cin >> std::ws, said);
      bool is = asked(said, who);
      printf("%d|%s|%d\n", is, who.c_str(), is && !who.empty() && (same_name(who, "Living room") || same_name(who, "Echo 2")));
    } else if (what == "alone") {  // how many, and how loud each piece was
      int n;
      std::cin >> n;
      Past p;
      for (float v; n > 0 && std::cin >> v; n--)
        p.add(v);
      printf("%d\n", p.alone());
    } else if (what == "passed") {
      uint32_t now, since, ms;
      std::cin >> now >> since >> ms;
      printf("%d\n", passed(now, since, ms));
    } else if (what == "tune") {  // a file and a name: every sample of it
      std::string file, name;
      std::cin >> file >> name;
      std::ifstream f(file, std::ios::binary);
      std::string b((std::istreambuf_iterator<char>(f)), {});
      for (int16_t v : unpack(reinterpret_cast<const uint8_t *>(b.data()), b.size(), name))
        printf("%d ", v);
      printf("\n");
    } else if (what == "bell") {
      auto b = bells(.42f, {{587.3f, 0, .09f, .22f}, {880, .085f, .12f, .24f}});
      printf("%d", int(b.size()));
      for (size_t i = 0; i < b.size(); i += 160)
        printf(" %d", b[i]);
      printf("\n");
    }
  }
}
