#pragma once
// Small things that need no device: how loud a voice is, how well a wake word was heard, whom a sentence
// calls, and the sounds. They follow internal/voice, internal/kin and internal/audio.

#include <algorithm>
#include <cmath>
#include <cstdint>
#include <cstring>
#include <string>
#include <vector>

#ifdef USE_ESP32
#include <esp_heap_caps.h>
#else
#include <cstdlib>
#endif

namespace esphome::igor {

/// Whether more than some milliseconds have passed since then. The loop looks at the clock once, and something
/// that began a moment after that look has not been going on for 49 days.
inline bool passed(uint32_t now, uint32_t since, uint32_t ms) {
  uint32_t on = now - since;
  return on > ms && on < UINT32_MAX - 60000;
}

/// Vivid is how strongly somebody speaks, 0 to 1: 0 is the room by itself, 1 the loudest of late.
struct Vivid {
  double room{0}, most{0}, now{0};
  double hear(double rms) {
    double db = 20 * std::log10(std::max(rms, .5));
    if (this->most == 0) {
      this->room = db;
      this->most = db + 24;
    }
    if (db < this->room) {
      this->room += (db - this->room) * .1;
    } else {
      this->room += std::min(db - this->room, 1.) * .016;
    }
    if (db > this->most) {
      this->most += (db - this->most) * .3;
    } else {
      this->most -= .03;
    }
    this->most = std::max(this->most, this->room + 16);
    double is = std::min(std::max((db - this->room - 5) / (this->most - this->room - 5), 0.), 1.);
    this->now += (is - this->now) * .5;
    return this->now;
  }
};

/// Past is how loud the last three seconds were, 20 ms at a time.
struct Past {
  static constexpr int N = 150;
  float is[N]{};
  uint32_t n{0};
  void add(float v) { this->is[this->n++ % N] = v; }
  /// Whether the voice ended with a word heard AFTER pieces ago: "stop", and not "stop running".
  static constexpr int AFTER = 20;
  bool alone() const {
    if (this->n < N)
      return false;
    double word = 0, then = 0;
    for (int i = 1; i <= 55; i++) {
      double v = this->is[(this->n - i) % N];
      i <= AFTER ? then += v / AFTER : word = std::max(word, v);
    }
    return then < .3 * word;
  }
  /// How far the last second's voice stands out of the room, in decibels.
  double score() const {
    int have = std::min<uint32_t>(this->n, N);
    if (have < 50)
      return 0;
    std::vector<float> all, last;
    for (int i = 1; i <= have; i++) {
      float v = this->is[(this->n - i) % N];
      all.push_back(v);
      if (i <= 50)
        last.push_back(v);
    }
    std::sort(all.begin(), all.end());
    std::sort(last.begin(), last.end());
    return 20 * std::log10((last[last.size() * 9 / 10] + 1.) / (all[all.size() / 10] + 1.));
  }
};

/// A sentence as it is compared: small letters, no marks, numbers as digits.
inline std::string plain(const std::string &s) {
  std::string t;
  for (size_t i = 0; i < s.size(); i++) {
    unsigned char c = s[i];
    if (c == 0xE2 && i + 2 < s.size() && (unsigned char) s[i + 1] == 0x80 && (unsigned char) s[i + 2] == 0x99) {
      i += 2;  // a typographic apostrophe
      continue;
    }
    if (std::string(".,!?'\"-").find(char(c)) != std::string::npos)
      continue;
    if (c == ' ' || c == '\t' || c == '\n') {
      if (!t.empty() && t.back() != ' ')
        t += ' ';
      continue;
    }
    t += c >= 'A' && c <= 'Z' ? char(c + 32) : char(c);
  }
  while (!t.empty() && t.back() == ' ')
    t.pop_back();
  static const char *const NUMBERS[][2] = {{" one", " 1"},  {" two", " 2"},  {" three", " 3"},
                                           {" four", " 4"}, {" five", " 5"}, {" six", " 6"}};
  for (auto &n : NUMBERS) {
    for (size_t at; (at = t.find(n[0])) != std::string::npos;)
      t.replace(at, std::string(n[0]).size(), n[1]);
  }
  return t;
}

inline bool cut(std::string &s, const char *front) {
  std::string f(front);
  if (s.size() <= f.size() || s.compare(0, f.size(), f) != 0)
    return false;
  s.erase(0, f.size());
  return true;
}

/// Whether a sentence is for the intercom. who is then the name that was said, "everyone", or "" for the usual one.
/// The caller still has to know the name: one that nobody has is for Home Assistant.
inline bool asked(const std::string &said, std::string &who) {
  std::string t = plain(said), b = t;
  who.clear();
  cut(b, "please ");
  cut(b, "start ") || cut(b, "open ") || cut(b, "use ");
  cut(b, "the ") || cut(b, "an ");
  if (b == "intercom")
    return true;
  cut(t, "please ") || cut(t, "can you ") || cut(t, "could you ");
  bool is = false;
  for (const char *f : {"call ", "intercom ", "buzz ", "ring ", "talk to ", "speak to ", "connect me to ", "connect me with "}) {
    if ((is = cut(t, f)))
      break;
  }
  if (!is && cut(t, "open ")) {
    cut(t, "the ") || cut(t, "an ");
    is = cut(t, "intercom to ") || cut(t, "intercom with ") || cut(t, "intercom in ");
  }
  if (!is)
    return false;
  for (const char *e : {"everyone", "everybody", "all rooms", "every room", "the house", "the whole house",
                        "all devices", "every device"}) {
    if (t == e) {
      who = "everyone";
      return true;
    }
  }
  if (t.size() > 7 && t.compare(t.size() - 7, 7, " please") == 0)
    t.erase(t.size() - 7);
  for (const char *f : {"the ", "my ", "our "})
    cut(t, f);
  who = t;
  return true;
}

/// Whether a name that was said is this one.
inline bool same_name(const std::string &said, const std::string &name) {
  std::string n = plain(name);
  return !n.empty() && (n == said || n == said + " room" || n + " room" == said);
}

/// Memory for what is large. The processor has little of its own, and much beside it.
template<typename T> struct Large {
  using value_type = T;
  Large() = default;
  template<typename U> Large(const Large<U> &) {}
  T *allocate(size_t n) {
#ifdef USE_ESP32
    void *p = heap_caps_malloc_prefer(n * sizeof(T), 2, MALLOC_CAP_SPIRAM, MALLOC_CAP_DEFAULT);
#else
    void *p = std::malloc(n * sizeof(T));
#endif
    if (p == nullptr)
      std::abort();
    return static_cast<T *>(p);
  }
  void deallocate(T *p, size_t) { std::free(p); }
  template<typename U> bool operator==(const Large<U> &) const { return true; }
};
using Sound = std::vector<int16_t, Large<int16_t>>;

struct Note {
  float hz, at, lasts, loud;
};

/// Finds a sound among those that cmd/igoresp packed, and unpacks it: IMA's four bits a sample. Empty when there is none.
inline Sound unpack(const uint8_t *p, size_t size, const std::string &name) {
  static const int16_t STEPS[89] = {
      7,    8,    9,    10,   11,   12,   13,   14,   16,   17,   19,   21,   23,    25,    28,    31,    34,    37,
      41,   45,   50,   55,   60,   66,   73,   80,   88,   97,   107,  118,  130,   143,   157,   173,   190,   209,
      230,  253,  279,  307,  337,  371,  408,  449,  494,  544,  598,  658,  724,   796,   876,   963,   1060,  1166,
      1282, 1411, 1552, 1707, 1878, 2066, 2272, 2499, 2749, 3024, 3327, 3660, 4026,  4428,  4871,  5358,  5894,  6484,
      7132, 7845, 8630, 9493, 10442, 11487, 12635, 13899, 15289, 16818, 18500, 20350, 22385, 24623, 27086, 29794, 32767};
  static const int8_t THEN[8] = {-1, -1, -1, -1, 2, 4, 6, 8};
  for (const uint8_t *end = p + size; p < end;) {
    size_t letters = *p++;
    bool it = name.size() == letters && std::memcmp(p, name.data(), letters) == 0;
    p += letters;
    size_t n = p[0] | p[1] << 8 | p[2] << 16 | size_t(p[3]) << 24;
    int at = p[4], v = 0;
    p += 5;
    if (!it) {
      p += (n + 1) / 2;
      continue;
    }
    Sound out(n);
    for (size_t i = 0; i < n; i++) {
      int code = p[i / 2] >> (i % 2 ? 4 : 0) & 15, step = STEPS[at], d = step >> 3;
      d += (code & 4 ? step : 0) + (code & 2 ? step >> 1 : 0) + (code & 1 ? step >> 2 : 0);
      v = std::min(std::max(code & 8 ? v - d : v + d, -32768), 32767);
      at = std::min(std::max(at + THEN[code & 7], 0), 88);
      out[i] = int16_t(v);
    }
    return out;
  }
  return {};
}

/// Soft bells, a little off, at 16 kHz.
inline Sound bells(float total, std::initializer_list<Note> notes) {
  constexpr float RATE = 16000;
  std::vector<float, Large<float>> out(size_t(total * RATE));
  for (auto &n : notes) {
    // Each of the three tones of a bell is a pointer that turns and shrinks: a few multiplications a sample
    // instead of a sine and an exponential, which take the processor seconds.
    struct Tone {
      float re, im, c, s;
    } tones[3];
    const float over[3][3] = {{1, 1, 1}, {2.01f, .32f, 2.5f}, {3.98f, .14f, 4}};  // pitch, loudness, how much sooner it is gone
    for (int k = 0; k < 3; k++) {
      double w = 2 * M_PI * n.hz * over[k][0] / RATE, d = std::exp(-double(over[k][2]) / n.lasts / RATE);
      tones[k] = {n.loud * over[k][1], 0, float(d * std::cos(w)), float(d * std::sin(w))};
    }
    size_t from = size_t(n.at * RATE), to = std::min(out.size(), from + size_t(n.lasts * 5 * RATE));
    for (size_t i = from; i < to; i++) {
      float v = 0;
      for (auto &t : tones) {
        v += t.im;
        float re = t.re * t.c - t.im * t.s;
        t.im = t.re * t.s + t.im * t.c;
        t.re = re;
      }
      out[i] += v * std::min((i - from) / (.004f * RATE), 1.f);
    }
  }
  Sound b(out.size());
  float fade = RATE / 100;
  for (size_t i = 0; i < out.size(); i++) {
    float v = out[i] * std::min((out.size() - i) / fade, 1.f);
    b[i] = int16_t(std::max(std::min(v, .95f), -.95f) * 32000);
  }
  return b;
}

}  // namespace esphome::igor
