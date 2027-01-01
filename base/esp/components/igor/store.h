#pragma once
// The settings as they are. What there is to set comes from the same list as on every other device: cmd/igoresp
// writes it down, and the firmware carries it. It writes only what somebody changed, and only once it has been
// quiet for a while.

#include "esphome/components/json/json_util.h"

#include "ring.h"

#include <functional>
#include <map>
#include <string>
#include <vector>

namespace esphome::igor {

struct SpiRam : ArduinoJson::Allocator {
  void *allocate(size_t n) override;
  void deallocate(void *p) override;
  void *reallocate(void *p, size_t n) override;
  static SpiRam *get();
};

struct Option {
  std::string value, name;
};

/// Reads and writes a piece of the device's storage by name.
bool nvs_load(const char *key, std::string &out);
bool nvs_save(const char *key, const std::string &v);

class Store {
 public:
  bool open(const uint8_t *gz, size_t size);
  bool has(const std::string &key) const { return this->defs_.count(key) > 0; }
  bool is(const char *key) const;
  double num(const char *key) const;
  std::string str(const char *key) const;
  /// False when it says to be the same as another.
  bool color(const char *key, Rgb &out) const;
  /// Empty when it was taken, or else what is wrong.
  std::string set(const std::string &key, JsonVariantConst v);
  std::string set(const char *key, bool v);
  std::string set(const char *key, double v);
  std::string set(const char *key, const char *v);
  /// The options of a choice that are only known once the device runs.
  void offer(const char *key, std::vector<Option> o) { this->offers_[key] = std::move(o); }
  bool shown(const std::string &key) const;
  /// The groups with their settings and values.
  void write(JsonArray groups, bool all) const;
  void watch(std::function<void(const std::string &)> f) { this->watch_.push_back(std::move(f)); }
  /// Keeps what changed, once it is time.
  void tick(uint32_t now);
  void save();
  void forget();

 protected:
  JsonVariantConst get_(const std::string &key) const;
  std::string clean_(JsonObjectConst d, JsonVariantConst v, JsonDocument &out) const;
  JsonDocument all_{SpiRam::get()}, is_{SpiRam::get()};
  std::map<std::string, JsonObjectConst> defs_;
  std::map<std::string, std::vector<Option>> offers_;
  std::vector<std::function<void(const std::string &)>> watch_;
  uint32_t changed_{0};
  bool dirty_{false};
};

}  // namespace esphome::igor
