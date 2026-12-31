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

// ---- The start: the same as internal/lights/start/start.go ----

inline constexpr double START_LONGEST = 75, START_SOUND = .3, START_LUB = START_SOUND, START_DUB = START_SOUND + .2,
                        START_LEAVE = START_SOUND + .52, START_MEET = START_SOUND + .76, START_FULL = START_MEET + .22,
                        START_SHUT = START_MEET + 1.45, START_ENDS = START_SHUT + .35;

inline double start_smooth(double x) {
  x = std::min(std::max(x, 0.), 1.);
  return x * x * (3 - 2 * x);
}

inline double start_beat(double x) { return x <= 0 ? 0 : start_smooth(x / .1) * std::exp(-std::max(x - .1, 0.) / .17); }

inline double start_waits(double away, double step, double t) {
  t = std::max(t, 0.);
  double in = start_smooth((1.15 * (1 - std::exp(-t / 10)) - away) / step + 1);
  double k = .16 + .1 * (1 - away), x = std::fmod(t, 1.4);
  for (int half = 0; half < 2; half++) {
    double at = x - half * .24 - .32 * away;
    if (at < 0 && t > 1.4)
      at += 1.4;
    k = std::max(k, (half ? .7 : 1.) * start_beat(at) * (1 - .35 * away));
  }
  return k * in;
}

inline double start_ends(double away, double step, double done, double &white) {
  double k = std::max(.75 * start_beat(done - START_LUB) * start_smooth((.2 - away) / step + 1),
                      start_beat(done - START_DUB) * start_smooth((.4 - away) / step + 1));
  white = 0;
  if (done >= START_LEAVE && done < START_FULL) {
    double x = std::min((done - START_LEAVE) / (START_MEET - START_LEAVE), 1.), d = x * x * (1 + step) - away;
    if (d > -step)
      k = std::max(k, start_smooth((d + step) / step) * (.45 + .55 * std::exp(-std::max(d, 0.) / .3)));
  }
  if (done >= START_MEET) {
    double since = done - START_MEET;
    k = std::max(k, start_smooth((since / (START_FULL - START_MEET) * (1 + step) - (1 - away)) / step));
    white = .55 * std::exp(-since / .16) * start_smooth((away - .45) / .4);
    if (done > START_FULL + .25) {
      double shuts = (done - START_FULL - .25) / (START_SHUT - START_FULL - .25);
      k *= start_smooth((1 + 2 * step - away - start_smooth(shuts) * (1 + 2 * step)) / (2 * step));
      k = std::max(k, .8 * (1 - away) * start_smooth((step * .5 - away) / step + .5) *
                          (1 - start_smooth((done - START_SHUT) / (START_ENDS - START_SHUT))));
    }
  }
  return k;
}

/// What n lights show t seconds after the power came on; done is how long it has been ready, or below 0.
inline void ring_start(const Rgb &color, double bright, double t, double done, Rgb *out, int n) {
  double step = 2 / std::max(double(n), 2.);
  bright = std::min(std::max(bright, 0.), 1.);
  for (int i = 0; i < n; i++) {
    double away = std::min(i, n - i) / std::max(n / 2., 1.), white = 0;
    double k = start_waits(away, step, t) * std::min(bright, .6);
    if (done >= 0) {
      double in = std::min(done / START_SOUND, 1.);
      k = k * (1 - in) * (1 - in) + start_ends(away, step, done, white) * std::min(bright, .8);
    }
    k = std::min(k, .8);
    k *= k;  // the eye sees the square root
    for (int j = 0; j < 3; j++)
      out[i].c[j] = done >= START_ENDS ? 0 : uint8_t(std::lround((color.c[j] + (255 - color.c[j]) * white) * k));
  }
}

}  // namespace esphome::igor
