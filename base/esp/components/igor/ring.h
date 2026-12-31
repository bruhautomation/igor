#pragma once
// What the ring shows: the same as internal/lights/lights.go, light for light. It uses nothing of ESPHome's,
// so that base/esp/tests can hold the two against each other.

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <string>

namespace esphome::igor {

enum class Phase : uint8_t { IDLE, LISTENING, THINKING, REPLYING, FAILED };

struct Rgb {
  uint8_t c[3]{0, 0, 0};
};

/// How something is shown: its movement and its color.
struct Style {
  std::string show;
  Rgb color;
};

struct Shine {
  Phase phase{Phase::IDLE};
  bool ringing{false}, muted{false}, lost{false};
  Rgb color;
  double bright{0}, dim{0}, speed{1};
  Style listen, think, reply, ring, mute, idle;
};

inline double ring_move(const std::string &show, int i, int n, double t, double level) {
  auto away = [&](double at) {
    double d = std::fabs(std::fmod(double(i) / n - at, 1.));
    return 2 * std::min(d, 1 - d);
  };
  auto wave = [&](double every) { return .5 - .5 * std::cos(2 * M_PI * t / every); };
  if (n < 3 && (show == "spin" || show == "wave" || show == "sparkle"))
    return .15 + .85 * wave(1.2);
  if (show == "gather") {
    double in = std::min(t / .3, 1.);
    return std::min((1 - away(0) * (1 - in * .75)) * in, 1.) * (.55 + .45 * std::min(level * 1.6, 1.));
  }
  if (show == "voice")
    return .35 + .65 * std::min(level * 1.4, 1.);
  if (show == "breathe")
    return .25 + .75 * wave(3.2);
  if (show == "spin") {
    double k = 1 - away(std::fmod(t * .8, 1.));
    return .12 + .88 * k * k * k;
  }
  if (show == "wave") {
    double k = std::max(1 - away(std::fmod(t * .4, 1.)), 1 - away(std::fmod(t * .4 + .5, 1.)));
    return .1 + .9 * std::pow(k, 4);
  }
  if (show == "sparkle") {
    double a = std::fmod(i * .618, 1.), b = std::fmod(i * .382, 1.);
    double k = .5 + .5 * std::sin(2 * M_PI * (t * (.5 + .6 * a) + b));
    return .06 + .94 * k * k * k;
  }
  if (show == "pulse")
    return .25 + .75 * (1 - wave(1));
  if (show == "flash")
    return std::fmod(t, .8) < .4 ? 1 : .06;
  if (show == "front" && i > 0)
    return 0;
  return 1;
}

inline Rgb ring_hue(double at) {
  Rgb out;
  for (int j = 0; j < 3; j++) {
    double d = std::fabs(std::fmod(at + j / 3. + 1, 1.) - .5);
    out.c[j] = uint8_t(std::lround(255 * std::min(std::max(2 - 6 * d, 0.), 1.)));
  }
  return out;
}

/// What n lights show t seconds into a state. volume is -1 unless it is being set. The first is the one at the front.
inline void ring_frame(const Shine &s, double volume, double t, double level, Rgb *out, int n) {
  for (int i = 0; i < n; i++)
    out[i] = Rgb{};
  auto show = [&](const Style &y, double bright) {
    for (int i = 0; i < n; i++) {
      Rgb c = y.color;
      if (y.show == "rainbow")
        c = ring_hue(double(i) / n + t * s.speed / 12);
      double at = y.show == "gather" ? t : t * s.speed;
      double k = std::min(std::max(ring_move(y.show, i, n, at, level), 0.), 1.) * bright;
      k *= k;  // the eye sees the square root
      for (int j = 0; j < 3; j++)
        out[i].c[j] = uint8_t(std::lround(c.c[j] * k));
    }
  };
  if (s.ringing) {
    show(s.ring, std::max(s.bright, .4));
  } else if (volume >= 0) {
    for (int i = 0; i < n; i++) {
      double k = std::min(std::max(volume * n - i, 0.), 1.) * std::max(s.bright, .25);
      for (int j = 0; j < 3; j++)
        out[i].c[j] = uint8_t(std::lround(s.color.c[j] * k * k));
    }
  } else if (s.phase == Phase::LISTENING) {
    show(s.listen, s.bright);
  } else if (s.phase == Phase::THINKING) {
    show(s.think, s.bright);
  } else if (s.phase == Phase::REPLYING) {
    show(s.reply, s.bright);
  } else if (s.muted) {  // that nobody listens is always to be seen
    show(s.mute, std::max(s.bright * .5, .18));
  } else if (s.lost && s.bright > 0) {
    show(Style{"front", Rgb{{255, 120, 0}}}, s.bright * .5);
  } else if (!s.idle.show.empty() && s.idle.show != "off" && s.bright > 0) {
    show(s.idle, s.dim);
  }
}

}  // namespace esphome::igor
