#include "store.h"

#include "esphome/core/hal.h"
#include "esphome/core/log.h"

#include <esp_heap_caps.h>
#include <nvs.h>
#include <miniz.h>

#include <cmath>
#include <cstdlib>
#include <cstring>

namespace esphome::igor {

static const char *const TAG = "igor.settings";

void *SpiRam::allocate(size_t n) { return heap_caps_malloc_prefer(n, 2, MALLOC_CAP_SPIRAM, MALLOC_CAP_DEFAULT); }
void SpiRam::deallocate(void *p) { heap_caps_free(p); }
void *SpiRam::reallocate(void *p, size_t n) {
  return heap_caps_realloc_prefer(p, n, 2, MALLOC_CAP_SPIRAM, MALLOC_CAP_DEFAULT);
}
SpiRam *SpiRam::get() {
  static SpiRam one;
  return &one;
}

bool nvs_load(const char *key, std::string &out) {
  nvs_handle_t h;
  if (nvs_open("igor", NVS_READONLY, &h) != ESP_OK)
    return false;
  size_t n = 0;
  bool ok = nvs_get_blob(h, key, nullptr, &n) == ESP_OK;
  if (ok) {
    out.resize(n);
    ok = nvs_get_blob(h, key, out.data(), &n) == ESP_OK;
  }
  nvs_close(h);
  return ok;
}

bool nvs_save(const char *key, const std::string &v) {
  nvs_handle_t h;
  if (nvs_open("igor", NVS_READWRITE, &h) != ESP_OK)
    return false;
  esp_err_t e = v.empty() ? nvs_erase_key(h, key) : nvs_set_blob(h, key, v.data(), v.size());
  bool ok = (e == ESP_OK || (v.empty() && e == ESP_ERR_NVS_NOT_FOUND)) && nvs_commit(h) == ESP_OK;
  nvs_close(h);
  return ok;
}

/// Unpacks what gzip made. The length of the whole is in its last four bytes.
static bool unpack(const uint8_t *gz, size_t size, char *&out, size_t &n) {
  if (size < 18 || gz[0] != 0x1f || gz[1] != 0x8b || gz[3] != 0)
    return false;
  memcpy(&n, gz + size - 4, 4);
  auto *d = static_cast<tinfl_decompressor *>(SpiRam::get()->allocate(sizeof(tinfl_decompressor)));
  out = static_cast<char *>(SpiRam::get()->allocate(n + 1));
  bool ok = false;
  if (d != nullptr && out != nullptr) {
    tinfl_init(d);
    size_t in = size - 18, made = n;
    ok = tinfl_decompress(d, gz + 10, &in, reinterpret_cast<mz_uint8 *>(out), reinterpret_cast<mz_uint8 *>(out), &made,
                          TINFL_FLAG_USING_NON_WRAPPING_OUTPUT_BUF) == TINFL_STATUS_DONE;
    out[ok ? made : 0] = 0;
  }
  SpiRam::get()->deallocate(d);
  return ok;
}

bool Store::open(const uint8_t *gz, size_t size) {
  char *text = nullptr;
  size_t n = 0;
  bool ok = unpack(gz, size, text, n) && deserializeJson(this->all_, text, n) == DeserializationError::Ok;
  SpiRam::get()->deallocate(text);
  if (!ok) {
    ESP_LOGE(TAG, "The list of settings cannot be read");
    return false;
  }
  for (JsonObjectConst g : this->all_["groups"].as<JsonArrayConst>()) {
    for (JsonObjectConst d : g["settings"].as<JsonArrayConst>())
      this->defs_[d["key"].as<std::string>()] = d;
  }
  this->is_.to<JsonObject>();
  std::string kept;
  if (nvs_load("settings", kept)) {
    JsonDocument was(SpiRam::get());
    if (deserializeJson(was, kept) != DeserializationError::Ok)
      ESP_LOGW(TAG, "The settings could not be read, so they start afresh");
    for (JsonPairConst p : was.as<JsonObjectConst>()) {
      auto d = this->defs_.find(p.key().c_str());
      JsonDocument v(SpiRam::get());
      if (d == this->defs_.end()) {
        this->is_[p.key()] = p.value();  // of a newer version: keep it
      } else if (this->clean_(d->second, p.value(), v).empty()) {
        this->is_[p.key()] = v;
      }
    }
    if (this->is_["night.on"].is<bool>()) {  // night mode had a switch of its own once
      if (!this->is_["night.on"].as<bool>())
        this->is_["night.by"] = "hand";
      this->is_.remove("night.on");
    }
  }
  return true;
}

JsonVariantConst Store::get_(const std::string &key) const {
  JsonVariantConst v = this->is_[key];
  if (!v.isNull())
    return v;
  auto d = this->defs_.find(key);
  return d == this->defs_.end() ? JsonVariantConst() : d->second["default"];
}

bool Store::is(const char *key) const { return this->get_(key).as<bool>(); }
double Store::num(const char *key) const { return this->get_(key).as<double>(); }
std::string Store::str(const char *key) const {
  const char *v = this->get_(key).as<const char *>();
  return v == nullptr ? "" : v;
}

static bool rgb(const char *v, Rgb &out) {
  if (v == nullptr || strlen(v) != 7 || v[0] != '#' || strspn(v + 1, "0123456789abcdef") != 6)
    return false;
  uint32_t n = strtoul(v + 1, nullptr, 16);
  out = Rgb{{uint8_t(n >> 16), uint8_t(n >> 8), uint8_t(n)}};
  return true;
}

bool Store::color(const char *key, Rgb &out) const {
  std::string v = this->str(key);
  auto d = this->defs_.find(key);
  if (d != this->defs_.end()) {
    for (JsonObjectConst o : d->second["options"].as<JsonArrayConst>()) {
      if (v == (o["Value"] | "")) {
        const char *c = o["Color"] | "";
        return rgb(c, out);
      }
    }
  }
  return rgb(v.c_str(), out);
}

std::string Store::clean_(JsonObjectConst d, JsonVariantConst v, JsonDocument &out) const {
  std::string kind = d["kind"] | "", name = d["name"] | "";
  if (kind == "switch") {
    if (v.is<bool>()) {
      out.set(v.as<bool>());
      return "";
    }
    if (v.is<const char *>()) {
      std::string s = v.as<const char *>();
      out.set(s == "true" || s == "on");
      return "";
    }
  } else if ((kind == "range" || kind == "time") && v.is<double>()) {
    double n = v.as<double>();
    if (std::isfinite(n)) {
      JsonArrayConst stops = d["stops"];
      if (kind == "time") {
        n = std::fmod(std::fmod(std::round(n), 1440) + 1440, 1440);
      } else if (stops.size() > 0) {
        double best = stops[0].as<double>();
        for (JsonVariantConst s : stops) {
          if (std::fabs(s.as<double>() - n) < std::fabs(best - n))
            best = s.as<double>();
        }
        n = best;
      } else {
        double least = d["min"] | 0., most = d["max"] | 0., step = d["step"] | 0.;
        if (step > 0)
          n = least + std::round((n - least) / step) * step;
        n = std::min(std::max(n, least), most);
      }
      out.set(n);
      return "";
    }
  } else if (v.is<const char *>()) {
    std::string s = v.as<const char *>();
    if (kind == "choice" || kind == "color") {
      if (kind == "color") {
        for (char &c : s)
          c = tolower(c);
      }
      auto offered = this->offers_.find(d["key"].as<std::string>());
      bool any = offered == this->offers_.end() && d["options"].as<JsonArrayConst>().size() == 0, known = any;
      Rgb c;
      if (kind == "color" && rgb(s.c_str(), c))
        known = true;
      if (offered != this->offers_.end()) {
        for (auto &o : offered->second)
          known |= o.value == s;
      }
      for (JsonObjectConst o : d["options"].as<JsonArrayConst>())
        known |= s == (o["Value"] | "");
      if (!known)
        return name + (kind == "color" ? ": \"" + s + "\" is not a color" : " has no choice \"" + s + "\"");
      out.set(s);
      return "";
    }
    if (kind == "text") {
      while (!s.empty() && isspace((unsigned char) s.back()))
        s.pop_back();
      while (!s.empty() && isspace((unsigned char) s.front()))
        s.erase(0, 1);
      if (s.size() > 400)
        return name + " is too long";
      out.set(s);
      return "";
    }
  }
  return name + " cannot be that";
}

std::string Store::set(const std::string &key, JsonVariantConst v) {
  auto d = this->defs_.find(key);
  if (d == this->defs_.end())
    return "this device has no such setting";
  JsonDocument to(SpiRam::get());
  std::string wrong = this->clean_(d->second, v, to);
  if (!wrong.empty())
    return wrong;
  if (this->get_(key) == to.as<JsonVariantConst>())
    return "";
  this->is_[key] = to;
  this->dirty_ = true;
  this->changed_ = millis();
  for (auto &f : this->watch_)
    f(key);
  return "";
}

std::string Store::set(const char *key, bool v) {
  JsonDocument d;
  d.set(v);
  return this->set(std::string(key), d.as<JsonVariantConst>());
}
std::string Store::set(const char *key, double v) {
  JsonDocument d;
  d.set(v);
  return this->set(std::string(key), d.as<JsonVariantConst>());
}
std::string Store::set(const char *key, const char *v) {
  JsonDocument d;
  d.set(v);
  return this->set(std::string(key), d.as<JsonVariantConst>());
}

bool Store::shown(const std::string &key) const {
  auto d = this->defs_.find(key);
  std::string when = d == this->defs_.end() ? "" : d->second["when"] | "";
  size_t eq = when.find('=');
  if (eq == std::string::npos)
    return true;
  std::string up = when.substr(0, eq), want = when.substr(eq + 1);
  if (this->has(up) && !this->shown(up))
    return false;
  JsonVariantConst v = this->get_(up);
  std::string is = v.is<bool>() ? (v.as<bool>() ? "true" : "false") : v.as<std::string>();
  if (want == "*")
    return !is.empty();
  return ("|" + want + "|").find("|" + is + "|") != std::string::npos;
}

void Store::write(JsonArray groups, bool all) const {
  for (JsonObjectConst g : this->all_["groups"].as<JsonArrayConst>()) {
    JsonObject o;
    JsonArray to;
    for (JsonObjectConst d : g["settings"].as<JsonArrayConst>()) {
      std::string key = d["key"].as<std::string>();
      if (!all && !this->shown(key))
        continue;
      if (o.isNull()) {
        o = groups.add<JsonObject>();
        o["id"] = g["id"];
        o["name"] = g["name"];
        to = o["settings"].to<JsonArray>();
      }
      JsonObject s = to.add<JsonObject>();
      for (JsonPairConst p : d) {
        if (p.key() != "default" && p.key() != "value")
          s[p.key()] = p.value();
      }
      s["value"] = this->get_(key);
      auto offered = this->offers_.find(key);
      if (offered != this->offers_.end()) {
        JsonArray list = s["options"].to<JsonArray>();
        for (auto &q : offered->second) {
          JsonObject c = list.add<JsonObject>();
          c["Value"] = q.value;
          c["Name"] = q.name;
        }
      }
    }
  }
}

void Store::tick(uint32_t now) {
  if (this->dirty_ && now - this->changed_ > 4000)
    this->save();
}

void Store::save() {
  if (!this->dirty_)
    return;
  std::string text;
  serializeJson(this->is_, text);
  this->dirty_ = false;
  if (!nvs_save("settings", text))
    ESP_LOGE(TAG, "The settings could not be kept");
}

void Store::forget() {
  nvs_handle_t h;
  if (nvs_open("igor", NVS_READWRITE, &h) == ESP_OK) {
    nvs_erase_all(h);
    nvs_commit(h);
    nvs_close(h);
  }
  this->dirty_ = false;
}

}  // namespace esphome::igor
