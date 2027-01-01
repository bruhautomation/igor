#include "igor.h"

#include "esphome/components/wifi/wifi_component.h"
#include "esphome/core/application.h"
#include "esphome/core/log.h"

#include <esp_app_desc.h>
#include <esp_heap_caps.h>
#include <esp_ota_ops.h>
#include <esp_random.h>
#include <freertos/task.h>
#include <psa/crypto.h>

#include <algorithm>
#include <cmath>
#include <cstring>

// The device's own page and what Home Assistant's panel asks of it: what internal/web answers, answered the same.

namespace esphome::igor {

static const char *const TAG = "igor.web";

/// What a file of this firmware can be told by, before it is trusted with the device.
#define MARK "IGOR-FIRMWARE:"

struct Buffer {
  char *p{nullptr};
  size_t n{0};
  explicit Buffer(size_t size) : p(static_cast<char *>(heap_caps_malloc(size + 1, MALLOC_CAP_SPIRAM))), n(size) {
    if (this->p != nullptr)
      this->p[size] = 0;
  }
  ~Buffer() { heap_caps_free(this->p); }
  Buffer(const Buffer &) = delete;
};

std::string sha256_hex(std::initializer_list<std::pair<const void *, size_t>> parts) {
  psa_hash_operation_t op = PSA_HASH_OPERATION_INIT;
  uint8_t out[32];
  size_t n = 0;
  psa_crypto_init();
  psa_hash_setup(&op, PSA_ALG_SHA_256);
  for (auto &p : parts)
    psa_hash_update(&op, static_cast<const uint8_t *>(p.first), p.second);
  psa_hash_finish(&op, out, sizeof(out), &n);
  std::string s;
  for (uint8_t b : out) {
    char h[3];
    snprintf(h, sizeof(h), "%02x", b);
    s += h;
  }
  return s;
}

static esp_err_t fail(httpd_req_t *r, const char *status, const std::string &say) {
  httpd_resp_set_status(r, status);
  httpd_resp_set_type(r, "text/plain; charset=utf-8");
  httpd_resp_sendstr(r, (say + "\n").c_str());
  return ESP_OK;
}

static esp_err_t send_json(httpd_req_t *r, const JsonDocument &d) {
  Buffer b(measureJson(d));
  if (b.p == nullptr)
    return fail(r, "500 Internal Server Error", "no memory");
  serializeJson(d, b.p, b.n + 1);
  httpd_resp_set_type(r, "application/json");
  httpd_resp_set_hdr(r, "Cache-Control", "no-store");
  return httpd_resp_send(r, b.p, b.n);
}

/// All of a request's body, or nothing when it is too long or breaks off.
static std::unique_ptr<Buffer> body(httpd_req_t *r, size_t most) {
  if (r->content_len > most)
    return nullptr;
  auto b = std::make_unique<Buffer>(r->content_len);
  if (b->p == nullptr)
    return nullptr;
  for (size_t at = 0; at < b->n;) {
    int n = httpd_req_recv(r, b->p + at, b->n - at);
    if (n == HTTPD_SOCK_ERR_TIMEOUT)
      continue;
    if (n <= 0)
      return nullptr;
    at += n;
  }
  return b;
}

static std::string header(httpd_req_t *r, const char *name) {
  size_t n = httpd_req_get_hdr_value_len(r, name);
  if (n == 0 || n > 1000)
    return "";
  std::string v(n + 1, 0);
  if (httpd_req_get_hdr_value_str(r, name, v.data(), n + 1) != ESP_OK)
    return "";
  v.resize(n);
  return v;
}

static std::string random_hex(int bytes) {
  std::string s;
  while (bytes-- > 0) {
    char h[3];
    snprintf(h, sizeof(h), "%02x", unsigned(esp_random() & 0xff));
    s += h;
  }
  return s;
}

static bool same(const std::string &a, const std::string &b) {
  uint8_t d = a.size() != b.size();
  for (size_t i = 0; i < a.size() && i < b.size(); i++)
    d |= a[i] ^ b[i];
  return d == 0;
}

/// Another site must not reach it through somebody's browser by a name of its own that leads here.
static bool own_host(std::string h) {
  if (!h.empty() && h[0] == '[') {
    size_t e = h.find(']');
    h = e == std::string::npos ? "" : h.substr(1, e - 1);
  } else {
    h = h.substr(0, h.find(':'));
  }
  auto ends = [&](const std::string &e) { return h.size() > e.size() && h.compare(h.size() - e.size(), e.size(), e) == 0; };
  if (h == "localhost" || ends(".local"))
    return true;
  if (ends(".nip.io"))
    h.resize(h.size() - 7);
  uint8_t a[16];
  return inet_pton(AF_INET, h.c_str(), a) == 1 || inet_pton(AF_INET6, h.c_str(), a) == 1;
}

bool Igor::in_loop_(std::function<void()> f) {
  SemaphoreHandle_t done = xSemaphoreCreateBinary();
  if (done == nullptr)
    return false;
  {
    std::lock_guard<std::mutex> l(this->jobs_lock_);
    this->jobs_.push_back([&f, done]() {
      f();
      xSemaphoreGive(done);
    });
  }
  xSemaphoreTake(done, portMAX_DELAY);
  vSemaphoreDelete(done);
  return true;
}

void Igor::serve_() {
  httpd_config_t c = HTTPD_DEFAULT_CONFIG();
  c.server_port = 80;
  c.stack_size = 10240;
  c.max_open_sockets = 5;
  c.lru_purge_enable = true;
  // A visitor who went away without a word would keep a place for ever. When they are all taken, nobody gets in.
  c.keep_alive_enable = true;
  c.keep_alive_idle = 20;
  c.keep_alive_interval = 5;
  c.keep_alive_count = 3;
  c.uri_match_fn = httpd_uri_match_wildcard;
  c.recv_wait_timeout = 10;
  c.send_wait_timeout = 10;
  if (httpd_start(&this->http_, &c) != ESP_OK) {
    this->http_ = nullptr;
    ESP_LOGE(TAG, "The page could not begin");
    return;
  }
  for (httpd_method_t m : {HTTP_GET, HTTP_POST}) {
    httpd_uri_t u{};
    u.uri = "/*";
    u.method = m;
    u.handler = Igor::answer_;
    u.user_ctx = this;
    httpd_register_uri_handler(this->http_, &u);
  }
}

bool Igor::known_(httpd_req_t *r) {
  std::string c = header(r, "Cookie");
  std::lock_guard<std::mutex> l(this->door_);
  for (size_t at = 0; (at = c.find("igor=", at)) != std::string::npos; at += 5) {
    if (at > 0 && c[at - 1] != ' ' && c[at - 1] != ';')
      continue;
    std::string v = c.substr(at + 5, 48);
    for (auto &k : this->visitors_) {
      if (same(k, v))
        return true;
    }
  }
  return false;
}

esp_err_t Igor::answer_(httpd_req_t *r) {
  auto *self = static_cast<Igor *>(r->user_ctx);
  httpd_resp_set_hdr(r, "X-Frame-Options", "DENY");
  httpd_resp_set_hdr(r, "X-Content-Type-Options", "nosniff");
  httpd_resp_set_hdr(r, "Referrer-Policy", "no-referrer");
  httpd_resp_set_hdr(r, "Connection", "close");
  if (!own_host(header(r, "Host")))
    return fail(r, "421 Misdirected Request", "Open this page by the device's address.");
  std::string path(r->uri, strcspn(r->uri, "?"));
  esp_err_t is = r->method == HTTP_GET            ? self->get_(r, path)
                 : header(r, "X-Igor").empty() ? fail(r, "403 Forbidden", "no")
                                               : self->post_(r, path);
  httpd_sess_trigger_close(r->handle, httpd_req_to_sockfd(r));  // the place is for the next one
  return is;
}

esp_err_t Igor::get_(httpd_req_t *r, const std::string &path) {
  if (path == "/") {
    httpd_resp_set_type(r, "text/html; charset=utf-8");
    httpd_resp_set_hdr(r, "Content-Encoding", "gzip");
    return httpd_resp_send(r, reinterpret_cast<const char *>(this->page_), this->page_size_);
  }
  if (path == "/api/mine")
    return this->mine_(r, false);
  if (path != "/api/state" && path != "/api/sensors")
    return fail(r, "404 Not Found", "404 page not found");
  if (!this->known_(r))
    return fail(r, "401 Unauthorized", "The code is needed.");
  return path == "/api/state" ? this->state_(r, strstr(r->uri, "?all=1") != nullptr) : this->senses_(r);
}

esp_err_t Igor::post_(httpd_req_t *r, const std::string &path) {
  if (path == "/api/enter")
    return this->enter_(r);
  if (path == "/api/mine")
    return this->mine_(r, true);
  if (!this->known_(r))
    return fail(r, "401 Unauthorized", "The code is needed.");
  if (path == "/api/set")
    return this->setting_(r);
  if (path == "/api/house")
    return this->house_(r);
  if (path == "/api/record")
    return this->record_(r);
  if (path == "/api/word")
    return this->word_(r);
  if (path == "/api/update")
    return this->renew_(r);
  if (path == "/api/forget") {
    bool did = false;
    this->in_loop_([&]() { did = this->forget_(); });
    return did ? httpd_resp_sendstr(r, "") : fail(r, "500 Internal Server Error", "It could not be forgotten.");
  }
  if (path == "/api/find") {
    this->here_till_ = millis() + 5000;
    return httpd_resp_sendstr(r, "");
  }
  return fail(r, "404 Not Found", "404 page not found");
}

// mine_ is how somebody without the code shows that the device is theirs: a button held for a while, after asking.
esp_err_t Igor::mine_(httpd_req_t *r, bool ask) {
  const char *is = "over";
  this->in_loop_([&]() {
    if (ask && !this->mine_waits_) {
      this->mine_done_ = false;
      this->mine_waits_ = true;
      this->mine_held_ = 0;
      this->mine_till_ = this->here_till_ = millis() + WAITS;
    }
    is = this->mine_waits_ ? "waiting" : this->mine_done_ ? "done" : "over";
  });
  std::string out = std::string("{\"how\":\"button\",\"state\":\"") + is + "\"}";
  httpd_resp_set_type(r, "application/json");
  httpd_resp_set_hdr(r, "Cache-Control", "no-store");
  return httpd_resp_sendstr(r, out.c_str());
}

esp_err_t Igor::enter_(httpd_req_t *r) {
  auto b = body(r, 1000);
  JsonDocument d;
  if (b == nullptr || deserializeJson(d, b->p, b->n) != DeserializationError::Ok)
    return fail(r, "400 Bad Request", "That was not a code.");
  std::string code = d["code"] | "", all, v;
  {
    std::lock_guard<std::mutex> l(this->door_);
    if (this->is_locked_ && millis() - this->locked_ < 60000)
      return fail(r, "429 Too Many Requests", "Too many tries. Wait a minute.");
    this->is_locked_ = false;
    if (!same(code, this->code_)) {
      if (++this->wrong_ >= 5) {
        this->wrong_ = 0;
        this->is_locked_ = true;
        this->locked_ = millis();
      }
      return fail(r, "403 Forbidden", "That is not the code.");
    }
    this->wrong_ = 0;
    v = random_hex(24);
    this->visitors_.push_back(v);
    if (this->visitors_.size() > 24)
      this->visitors_.erase(this->visitors_.begin());
    for (auto &k : this->visitors_)
      all += k + "\n";
  }
  nvs_save("visitors", all);
  std::string cookie = "igor=" + v + "; Path=/; Max-Age=15552000; HttpOnly; SameSite=Lax";
  httpd_resp_set_hdr(r, "Set-Cookie", cookie.c_str());
  return httpd_resp_sendstr(r, "");
}

esp_err_t Igor::state_(httpd_req_t *r, bool all) {
  JsonDocument d(SpiRam::get());
  this->in_loop_([&]() {
    std::string name = this->set.str("device.name");
    d["name"] = name.empty() ? App.get_friendly_name().str() : name;
    d["node"] = App.get_name().str();
    d["model"] = this->model_;
    d["version"] = this->version_;
    d["up"] = this->up_;
    d["signed"] = false;
    d["house"] = "";
    d["screen"] = false;
    d["mic"] = d["speaker"] = d["alone"] = true;
    d["through"] = false;
    d["kin"] = Kin::PORT;
    JsonObject u = d["update"].to<JsonObject>();
    u["arch"] = this->device_;
    u["system"] = "";
    u["can"] = true;
    if (this->wants_)
      u["wants"] = true;
    if (!this->said_.empty())
      u["said"] = this->said_;
    this->set.write(d["groups"].to<JsonArray>(), all);
    JsonObject w = d["words"].to<JsonObject>();
    for (auto &o : this->own_)
      w[o.id] = o.sum;
  });
  return send_json(r, d);
}

esp_err_t Igor::senses_(httpd_req_t *r) {
  JsonDocument d(SpiRam::get());
  this->in_loop_([&]() {
    JsonArray all = d["all"].to<JsonArray>();
    auto add = [&](const char *id, const char *name, double v, const char *unit, const std::string &say) {
      JsonObject o = all.add<JsonObject>();
      o["id"] = id;
      o["name"] = name;
      o["value"] = v;
      if (*unit != 0)
        o["unit"] = unit;
      o["say"] = say;
      return o;
    };
    float loud = this->level_;
    add("sound", "Sound", std::round(loud * 1000) / 10, "%",
        this->muted() ? "Microphone off" : loud < .02 ? "Quiet" : loud < .15 ? "Some sound" : "Loud");
    int8_t s = wifi::global_wifi_component->wifi_rssi();
    if (s < 0)
      add("wifi", "Wi-Fi", s, "dBm", s > -60 ? "Strong" : s > -72 ? "Good" : s > -80 ? "Weak" : "Very weak")["more"] =
          print("%d dBm", int(s));
    float t = this->numbers_.count("heat") > 0 ? this->numbers_["heat"]->state : NAN;
    if (std::isfinite(t))
      add("heat.cpu", "Processor", std::round(t * 10) / 10, "°C", print("%.0f °C", t));
    d["night"] = this->night();
  });
  return send_json(r, d);
}

esp_err_t Igor::setting_(httpd_req_t *r) {
  auto b = body(r, 100000);
  JsonDocument d(SpiRam::get()), out(SpiRam::get());
  if (b == nullptr || deserializeJson(d, b->p, b->n) != DeserializationError::Ok)
    return fail(r, "400 Bad Request", "That could not be read.");
  if (d["set"].is<JsonObject>()) {
    out.to<JsonObject>();
    this->in_loop_([&]() {
      for (JsonPairConst p : d["set"].as<JsonObjectConst>()) {
        std::string wrong = this->set.set(std::string(p.key().c_str()), p.value());
        if (!wrong.empty())
          out[p.key()] = wrong;
      }
    });
    return send_json(r, out);
  }
  std::string wrong;
  this->in_loop_([&]() { wrong = this->set.set(std::string(d["key"] | ""), d["value"].as<JsonVariantConst>()); });
  return wrong.empty() ? httpd_resp_sendstr(r, "") : fail(r, "400 Bad Request", wrong);
}

/// Minutes after midnight here, of a time written as RFC 3339; -1 when it is none.
static int minutes_here(const char *s) {
  int y, mo, d, h, mi, se, oh = 0, om = 0;
  if (sscanf(s, "%d-%d-%dT%d:%d:%d", &y, &mo, &d, &h, &mi, &se) != 6)
    return -1;
  const char *z = strpbrk(s + 19, "+-Z");
  if (z == nullptr)
    return -1;
  int sign = *z == '-' ? -1 : 1;
  if (*z != 'Z')
    sscanf(z + 1, "%d:%d", &oh, &om);
  y -= mo <= 2;  // days since 1970, after Howard Hinnant
  int64_t era = y / 400, yoe = y - era * 400, doy = (153 * (mo + (mo > 2 ? -3 : 9)) + 2) / 5 + d - 1;
  int64_t days = era * 146097 + yoe * 365 + yoe / 4 - yoe / 100 + doy - 719468;
  ESPTime t = ESPTime::from_epoch_local(days * 86400 + h * 3600 + mi * 60 + se - sign * (oh * 3600 + om * 60));
  return t.hour * 60 + t.minute;
}

esp_err_t Igor::house_(httpd_req_t *r) {
  auto b = body(r, 100000);
  if (b == nullptr)
    return fail(r, "400 Bad Request", "That could not be read.");
  JsonDocument d(SpiRam::get());
  if (deserializeJson(d, static_cast<const char *>(b->p), b->n) != DeserializationError::Ok)
    return fail(r, "400 Bad Request", "That could not be read.");
  std::string wrong;
  this->in_loop_([&]() {
    if (!(wrong = this->kin.told(std::string(b->p, b->n))).empty())
      return;
    int rise = minutes_here(d["rise"] | ""), sets = minutes_here(d["set"] | "");
    if (rise >= 0 && sets >= 0) {
      this->rise_ = rise;
      this->sets_ = sets;
    }
    std::string latest = d["latest"] | "", news = d["news"] | "";
    if (latest != this->latest_ || news != this->news_) {
      this->latest_ = latest;
      this->news_ = news;
      this->versions_();
    }
  });
  return wrong.empty() ? httpd_resp_sendstr(r, "") : fail(r, "400 Bad Request", wrong);
}

struct Taking {
  Igor *self;
  httpd_req_t *r;
  std::unique_ptr<Buffer> to;
  uint32_t ms;
  SemaphoreHandle_t done;
  bool *stopped;
};

esp_err_t Igor::record_(httpd_req_t *r) {
  auto b = body(r, 10000);
  JsonDocument d;
  double seconds = 0;
  if (b != nullptr && deserializeJson(d, b->p, b->n) == DeserializationError::Ok)
    seconds = d["seconds"] | 0.;
  if (!(seconds >= 1 && seconds <= 30) || strlen(d["say"] | "") > 200)
    return fail(r, "400 Bad Request", "That could not be read.");
  size_t want = size_t(seconds * 16000);
  auto to = std::make_unique<Buffer>(44 + 2 * want);
  if (to->p == nullptr)
    return fail(r, "409 Conflict", "it has no memory left for that");
  std::string wrong;
  this->in_loop_([&]() {
    if (this->muted()) {
      wrong = "its microphone is off";
    } else if (this->is_ != Phase::IDLE || this->ringing_ || this->taking_ || this->kin.state() != Call::OFF) {
      wrong = "it is in the middle of something";
    } else {
      xSemaphoreTake(this->take_done_, 0);
      this->effect_(this->beep_);
      this->take_ = reinterpret_cast<int16_t *>(to->p + 44);
      this->take_want_ = want;
      this->take_have_ = 0;
      this->take_stopped_ = false;
      this->take_from_ = millis() + 450;
      this->taking_ = true;
      this->dress_();
    }
  });
  if (!wrong.empty())
    return fail(r, "409 Conflict", wrong);
  // It takes a while: the page goes on answering meanwhile.
  httpd_req_t *later = nullptr;
  auto *t = new Taking{this, nullptr, std::move(to), uint32_t(seconds * 1000) + 4000, this->take_done_, &this->take_stopped_};
  if (httpd_req_async_handler_begin(r, &later) != ESP_OK) {
    this->taking_ = false;
    vTaskDelay(pdMS_TO_TICKS(60));
    delete t;
    return ESP_FAIL;
  }
  t->r = later;
  auto run = [](void *arg) {
    {
      std::unique_ptr<Taking> t(static_cast<Taking *>(arg));
      bool got = xSemaphoreTake(t->done, pdMS_TO_TICKS(t->ms)) == pdTRUE && !*t->stopped;
      t->self->taking_ = false;
      vTaskDelay(pdMS_TO_TICKS(60));  // the microphone's task may be in the middle of it
      if (got) {
        uint32_t n = t->to->n - 44, whole = n + 36, sixteen = 16, rate = 16000, per = 32000;
        uint16_t one = 1, block = 2, bits = 16;
        char *h = t->to->p;
        memcpy(h, "RIFF", 4), memcpy(h + 4, &whole, 4), memcpy(h + 8, "WAVEfmt ", 8), memcpy(h + 16, &sixteen, 4);
        memcpy(h + 20, &one, 2), memcpy(h + 22, &one, 2), memcpy(h + 24, &rate, 4), memcpy(h + 28, &per, 4);
        memcpy(h + 32, &block, 2), memcpy(h + 34, &bits, 2), memcpy(h + 36, "data", 4), memcpy(h + 40, &n, 4);
        httpd_resp_set_type(t->r, "audio/wav");
        httpd_resp_send(t->r, h, t->to->n);
      } else {
        fail(t->r, "409 Conflict", *t->stopped ? "it was stopped" : "its microphone gives nothing");
      }
      httpd_req_async_handler_complete(t->r);
    }
    vTaskDelete(nullptr);
  };
  if (xTaskCreate(run, "igor_take", 5120, t, 5, nullptr) != pdPASS) {
    this->taking_ = false;
    vTaskDelay(pdMS_TO_TICKS(60));
    fail(later, "409 Conflict", "it has no memory left for that");
    httpd_req_async_handler_complete(later);
    delete t;
  }
  return ESP_OK;
}

/// Finds the text of "model" in the outermost object: it is far too long for the reader of JSON.
static bool find_model(char *s, size_t n, char *&from, size_t &len) {
  int depth = 0;
  bool key = false;
  for (size_t i = 0; i < n; i++) {
    if (s[i] == '{' || s[i] == '[') {
      depth++;
    } else if (s[i] == '}' || s[i] == ']') {
      depth--;
    } else if (s[i] == '"') {
      size_t a = ++i;
      while (i < n && s[i] != '"')
        i += s[i] == '\\' ? 2 : 1;
      if (i >= n)
        return false;
      if (key) {
        from = s + a;
        len = i - a;
        return true;
      }
      size_t c = i + 1;
      while (c < n && isspace((unsigned char) s[c]))
        c++;
      key = depth == 1 && i - a == 5 && memcmp(s + a, "model", 5) == 0 && c < n && s[c] == ':';
    } else if (key && s[i] != ':' && !isspace((unsigned char) s[i])) {
      key = false;
    }
  }
  return false;
}

/// Undoes base64 where it stands.
static bool unbase(char *s, size_t n, size_t &out) {
  uint32_t v = 0;
  int bits = 0;
  out = 0;
  for (size_t i = 0; i < n; i++) {
    char c = s[i];
    int x = c >= 'A' && c <= 'Z'   ? c - 'A'
            : c >= 'a' && c <= 'z' ? c - 'a' + 26
            : c >= '0' && c <= '9' ? c - '0' + 52
            : c == '+'             ? 62
            : c == '/'             ? 63
                                   : -1;
    if (c == '=' || c == '\\')
      continue;
    if (x < 0)
      return false;
    v = v << 6 | uint32_t(x);
    if ((bits += 6) >= 8)
      s[out++] = char(v >> (bits -= 8));
  }
  return true;
}

esp_err_t Igor::word_(httpd_req_t *r) {
  auto b = body(r, 1 << 20);
  JsonDocument d(SpiRam::get()), filter;
  filter["id"] = filter["config"] = true;
  if (b == nullptr || deserializeJson(d, static_cast<const char *>(b->p), b->n, DeserializationOption::Filter(filter)) !=
                          DeserializationError::Ok)
    return fail(r, "400 Bad Request", "That could not be read.");
  std::string id = d["id"] | "", config, wrong;
  char *model = nullptr;
  size_t n = 0, size = 0;
  bool there = find_model(b->p, b->n, model, n) && n > 0;
  if (there && !unbase(model, n, size))
    return fail(r, "400 Bad Request", "That could not be read.");
  if (there) {
    // The version is reckoned from the description as it was sent, letter for letter.
    const char *at = strstr(b->p, "\"config\":");
    if (at != nullptr && at < model) {
      at += 9;
      int depth = 0;
      bool in = false;
      for (const char *q = at; *q != 0; q++) {
        if (in) {
          if (*q == '\\')
            q++;
          else if (*q == '"')
            in = false;
        } else if (*q == '"') {
          in = true;
        } else if (*q == '{') {
          depth++;
        } else if (*q == '}' && --depth == 0) {
          config.assign(at, q + 1);
          break;
        }
      }
    }
    if (config.empty())
      serializeJson(d["config"], config);
  }
  this->in_loop_([&]() {
    wrong = there ? this->learn_(id, config, reinterpret_cast<uint8_t *>(model), size) : this->forget_(id);
  });
  return wrong.empty() ? httpd_resp_sendstr(r, "") : fail(r, "400 Bad Request", wrong);
}

esp_err_t Igor::renew_(httpd_req_t *r) {
  // It stands in the program, where another device looks for it before it takes this one's.
  // The compiler and the linker drop what nothing reads at run time, so it is read through a volatile pointer.
  static const char MINE[] = MARK IGOR_DEVICE ":" IGOR_VERSION ":";
  const char *volatile mark = MINE;
  std::string want = header(r, "X-Igor-Sum"), is = std::string(MARK) + this->device_ + ":", said;
  const esp_partition_t *p = esp_ota_get_next_update_partition(nullptr);
  bool busy = this->renewing_.exchange(true);
  if (busy || this->is_ != Phase::IDLE || this->ringing_ || this->kin.state() != Call::OFF) {
    if (!busy)
      this->renewing_ = false;
    return fail(r, "409 Conflict", "It is busy. Try again in a while.");
  }
  auto stop = [&](const char *status, const std::string &say) {
    this->in_loop_([&]() {
      this->said_ = "failed: " + say;
      this->mww_->start();
    });
    this->renewing_ = false;
    return fail(r, status, say);
  };
  if (p == nullptr || r->content_len < 200000 || r->content_len > p->size || want.size() != 64 || *mark != 'I')
    return stop("400 Bad Request", "This is not a version for this device.");
  this->in_loop_([this]() {
    this->said_ = "taking";
    this->mww_->stop();
  });
  constexpr size_t PIECE = 8192, KEEP = 96;
  Buffer b(KEEP + PIECE);
  esp_ota_handle_t h = 0;
  if (b.p == nullptr || esp_ota_begin(p, OTA_WITH_SEQUENTIAL_WRITES, &h) != ESP_OK)
    return stop("500 Internal Server Error", "It could not be written.");
  psa_hash_operation_t op = PSA_HASH_OPERATION_INIT;
  psa_crypto_init();
  psa_hash_setup(&op, PSA_ALG_SHA_256);
  size_t left = r->content_len, had = 0;
  bool mine = false, ok = true;
  while (left > 0 && ok) {
    int n = httpd_req_recv(r, b.p + had, std::min(PIECE, left));
    if (n == HTTPD_SOCK_ERR_TIMEOUT)
      continue;
    if (n <= 0) {
      ok = false;
      break;
    }
    psa_hash_update(&op, reinterpret_cast<uint8_t *>(b.p + had), n);
    ok = esp_ota_write(h, b.p + had, n) == ESP_OK;
    left -= n;
    size_t have = had + n;
    mine = mine || std::search(b.p, b.p + have, is.begin(), is.end()) != b.p + have;
    size_t keep = std::min(have, KEEP);
    memmove(b.p, b.p + have - keep, keep);
    had = keep;
  }
  uint8_t sum[32];
  size_t n = 0;
  psa_hash_finish(&op, sum, sizeof(sum), &n);
  std::string got;
  for (uint8_t x : sum)
    got += print("%02x", x);
  if (!ok || got != want || !mine) {
    esp_ota_abort(h);
    return stop("400 Bad Request", !ok ? "It did not arrive whole." : got != want ? "It was damaged on the way." : "This is not a version for this device.");
  }
  if (esp_ota_end(h) != ESP_OK || esp_ota_set_boot_partition(p) != ESP_OK)
    return stop("400 Bad Request", "This version cannot be started.");
  nvs_save("renewed", this->version_);
  httpd_resp_sendstr(r, "");
  this->in_loop_([this]() {
    this->said_ = "restarting";
    this->set.save();
    this->set_timeout("again", 1000, []() { App.safe_reboot(); });
  });
  return ESP_OK;
}

}  // namespace esphome::igor
