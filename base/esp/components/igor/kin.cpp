#include "kin.h"
#include "store.h"

#include "esphome/core/hal.h"
#include "esphome/core/log.h"

#include <esp_random.h>
#include <sys/time.h>

#include <algorithm>
#include <cerrno>
#include <cmath>
#include <cstring>
#include <strings.h>

namespace esphome::igor {

static const char *const TAG = "igor.kin";

enum : uint8_t { CLAIM = 1, TAKEN, INVITE, ACCEPT, REFUSE, SOUND, BYE, SILENCE };

static const char *const MARK = "igor1";
static constexpr size_t FIRST = 3, MOST = 9;  // messages before the first is heard, and that may wait
static constexpr uint32_t LONGEST = 90000, PATIENT = 35000, LOST = 6000, WAIT = 260;

static uint64_t unix_nanos() {
  timeval t;
  gettimeofday(&t, nullptr);
  return uint64_t(t.tv_sec) * 1000000000ULL + uint64_t(t.tv_usec) * 1000ULL;
}

static void put64(uint8_t *b, uint64_t v) {
  for (int i = 0; i < 8; i++)
    b[i] = uint8_t(v >> (56 - 8 * i));
}
static uint64_t get64(const uint8_t *b) {
  uint64_t v = 0;
  for (int i = 0; i < 8; i++)
    v = v << 8 | b[i];
  return v;
}

bool Kin::Heard::fresh(uint64_t v) {
  if (v + 3000000000ULL < this->top || std::find(this->past.begin(), this->past.end(), v) != this->past.end())
    return false;
  this->past[this->n++ % this->past.size()] = v;
  this->top = std::max(this->top, v);
  return true;
}

static bool address(const std::string &s, sockaddr_in &out) {
  size_t c = s.find(':');
  out = {};
  out.sin_family = AF_INET;
  out.sin_port = htons(c == std::string::npos ? Kin::PORT : atoi(s.c_str() + c + 1));
  return inet_pton(AF_INET, s.substr(0, c).c_str(), &out.sin_addr) == 1;
}

bool Kin::take_(const std::string &json) {
  JsonDocument d(SpiRam::get());
  if (deserializeJson(d, json) != DeserializationError::Ok)
    return false;
  std::string hex = d["key"] | "";
  uint8_t key[32];
  if (hex.size() != 64 || hex.find_first_not_of("0123456789abcdefABCDEF") != std::string::npos)
    return false;
  for (int i = 0; i < 32; i++)
    key[i] = uint8_t(strtoul(hex.substr(2 * i, 2).c_str(), nullptr, 16));
  std::vector<Peer> peers;
  for (JsonObjectConst p : d["peers"].as<JsonArrayConst>()) {
    Peer q{p["id"] | "", p["name"] | "", p["room"] | "", p["address"] | "", p["mic"] | false, p["speaker"] | false, {}};
    if (!q.id.empty() && q.id != this->id && address(q.address, q.at) && peers.size() < 64)
      peers.push_back(q);
  }
  std::sort(peers.begin(), peers.end(),
            [](const Peer &a, const Peer &b) { return strcasecmp(a.name.c_str(), b.name.c_str()) < 0; });
  psa_crypto_init();
  if (this->key_ != 0)
    psa_destroy_key(this->key_);
  this->key_ = 0;
  psa_key_attributes_t a = PSA_KEY_ATTRIBUTES_INIT;
  psa_set_key_type(&a, PSA_KEY_TYPE_AES);
  psa_set_key_bits(&a, 256);
  psa_set_key_algorithm(&a, PSA_ALG_GCM);
  psa_set_key_usage_flags(&a, PSA_KEY_USAGE_ENCRYPT | PSA_KEY_USAGE_DECRYPT);
  bool ok = psa_import_key(&a, key, sizeof(key), &this->key_) == PSA_SUCCESS;
  memset(key, 0, sizeof(key));
  this->peers_ = std::move(peers);
  return ok;
}

std::string Kin::told(const std::string &json) {
  // Only the key and who there is are kept: the rest changes every day.
  JsonDocument d(SpiRam::get()), keep(SpiRam::get());
  if (deserializeJson(d, json) != DeserializationError::Ok)
    return "That could not be read.";
  keep["key"] = d["key"];
  keep["peers"] = d["peers"];
  std::string text;
  serializeJson(keep, text);
  if (text == this->kept_)
    return "";
  if (!this->take_(text))
    return "the key is not one";
  this->kept_ = text;
  nvs_save("house", text);
  ESP_LOGI(TAG, "%u other devices", (unsigned) this->peers_.size());
  if (this->changed)
    this->changed();
  return "";
}

void Kin::load() {
  std::string text;
  if (nvs_load("house", text) && this->take_(text))
    this->kept_ = text;
}

const Peer *Kin::find(const std::string &who) const {
  if (who.empty())
    return nullptr;
  for (auto by : {&Peer::id, &Peer::name, &Peer::room}) {
    for (auto &p : this->peers_) {
      if (strcasecmp((p.*by).c_str(), who.c_str()) == 0)
        return &p;
    }
  }
  return nullptr;
}

void Kin::open_() {
  this->fd_ = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
  if (this->fd_ < 0)
    return;
  sockaddr_in a{};
  a.sin_family = AF_INET;
  a.sin_port = htons(PORT);
  a.sin_addr.s_addr = htonl(INADDR_ANY);
  if (bind(this->fd_, reinterpret_cast<sockaddr *>(&a), sizeof(a)) != 0) {
    close(this->fd_);
    this->fd_ = -1;
    return;
  }
  fcntl(this->fd_, F_SETFL, fcntl(this->fd_, F_GETFL, 0) | O_NONBLOCK);
}

void Kin::send_(const Peer &p, uint8_t what, const uint8_t *body, size_t n) {
  static uint8_t in[1024], out[1100];
  if (this->fd_ < 0 || this->key_ == 0 || 10 + this->id.size() + n > sizeof(in))
    return;
  this->last_ = std::max(this->last_ + 1, unix_nanos());
  in[0] = what;
  put64(in + 1, this->last_);
  in[9] = uint8_t(this->id.size());
  memcpy(in + 10, this->id.data(), this->id.size());
  if (n > 0)
    memcpy(in + 10 + this->id.size(), body, n);
  esp_fill_random(out, 12);
  std::string to = MARK + p.id;
  size_t made = 0;
  if (psa_aead_encrypt(this->key_, PSA_ALG_GCM, out, 12, reinterpret_cast<const uint8_t *>(to.data()), to.size(), in,
                       10 + this->id.size() + n, out + 12, sizeof(out) - 12, &made) != PSA_SUCCESS)
    return;
  sendto(this->fd_, out, 12 + made, 0, reinterpret_cast<const sockaddr *>(&p.at), sizeof(p.at));
}

void Kin::sign_(const Peer &p, uint8_t what, int more) {
  uint32_t id = htonl(this->call_);
  uint8_t b[5];
  memcpy(b, &id, 4);
  b[4] = uint8_t(more);
  this->send_(p, what, b, more < 0 ? 4 : 5);
}

void Kin::read_(const uint8_t *b, size_t n, const sockaddr_in &from) {
  static uint8_t in[1100];
  if (this->key_ == 0 || n < 12 + 16 + 10 || n > sizeof(in))
    return;
  std::string to = MARK + this->id;
  size_t m = 0;
  if (psa_aead_decrypt(this->key_, PSA_ALG_GCM, b, 12, reinterpret_cast<const uint8_t *>(to.data()), to.size(), b + 12,
                       n - 12, in, sizeof(in), &m) != PSA_SUCCESS ||
      m < 10 || m < size_t(10 + in[9]))
    return;
  uint64_t when = get64(in + 1), now = unix_nanos();
  // An old one, sent again by somebody who recorded it, is no use to them.
  if ((now > when ? now - when : when - now) > 120000000000ULL)
    return;
  std::string id(reinterpret_cast<char *>(in + 10), in[9]);
  const uint8_t *body = in + 10 + in[9];
  size_t len = m - 10 - in[9];
  auto p = std::find_if(this->peers_.begin(), this->peers_.end(), [&](const Peer &q) { return q.id == id; });
  if (p == this->peers_.end() || !this->seen_[id].fresh(when))
    return;
  p->at = from;  // the network may have given it another address
  if (in[0] == CLAIM && len >= 8) {
    uint64_t bits = get64(body);
    Bid bid;
    memcpy(&bid.score, &bits, 8);
    bid.at = millis();
    this->claims_[id] = bid;
  } else if (in[0] == TAKEN) {
    this->claims_[id] = Bid{0, true, millis()};
  } else if (in[0] >= INVITE) {
    this->hear_(*p, in[0], body, len);
  }
}

bool Kin::claim(double score) {
  if (this->fd_ < 0 || this->key_ == 0 ||
      std::none_of(this->peers_.begin(), this->peers_.end(), [](const Peer &p) { return p.mic; }))
    return false;
  this->score_ = score;
  this->claimed_ = millis();
  this->claiming_ = 1;
  return true;
}

void Kin::set_(Call c, const Peer &p, const std::string &note) {
  this->is_ = c;
  this->with_ = p;
  this->note_ = note;
  this->other_deaf_ = false;
  this->since_ = this->sign_at_ = this->asked_ = millis();
  this->flows_ = false;
  this->in_.clear();
  this->speaks_ = c == Call::TALKING || c == Call::TELLING;
  if (!this->speaks_) {
    std::lock_guard<std::mutex> l(this->said_lock_);
    this->said_.clear();
  }
  if (c == Call::OFF) {
    this->to_.clear();
    this->past_ = this->call_;
  }
  static const char *const NAMES[] = {"off", "calling", "ringing", "talking", "telling", "hearing"};
  ESP_LOGI(TAG, "Intercom: %s %s %s", NAMES[int(c)], p.name.c_str(), note.c_str());
  if (this->called)
    this->called();
}

void Kin::start(const Peer &p) {
  if (this->is_ != Call::OFF)
    return;
  Peer q = p;
  this->call_ = uint32_t(unix_nanos() / 1000000);
  this->to_ = {q};
  this->set_(Call::CALLING, q);
  this->invite_();
}

void Kin::everyone() {
  if (this->is_ != Call::OFF)
    return;
  std::vector<Peer> to;
  for (auto &p : this->peers_) {
    if (p.speaker)
      to.push_back(p);
  }
  if (to.empty())
    return;
  this->call_ = uint32_t(unix_nanos() / 1000000);
  this->to_ = to;
  this->set_(Call::TELLING, Peer{});
  this->invite_();
}

void Kin::invite_() {
  for (auto &p : this->to_)
    this->sign_(p, INVITE, this->is_ == Call::TELLING ? 1 : 0);
}

void Kin::accept() {
  if (this->is_ != Call::RINGING)
    return;
  Peer p = this->with_;
  this->to_ = {p};
  this->set_(Call::TALKING, p);
  this->sign_(p, ACCEPT);
}

void Kin::end_(const std::string &note) {
  if (this->is_ == Call::OFF)
    return;
  std::vector<Peer> to = this->to_;
  uint8_t what = BYE;
  if (this->is_ == Call::RINGING) {
    to = {this->with_};
    what = REFUSE;
  }
  if (this->is_ == Call::HEARING)  // the others go on hearing it
    to.clear();
  Peer with = this->with_;
  this->set_(Call::OFF, with, note);
  for (int i = 0; i < 2; i++) {
    for (auto &p : to)
      this->sign_(p, what);
  }
}

void Kin::hear_(const Peer &from, uint8_t what, const uint8_t *b, size_t n) {
  if (n < 4)
    return;
  Peer p = from;
  uint32_t id;
  memcpy(&id, b, 4);
  id = ntohl(id);
  b += 4;
  n -= 4;
  bool same = this->is_ != Call::OFF && this->call_ == id && (this->with_.id == p.id || this->is_ == Call::TELLING);
  if (same)
    this->sign_at_ = millis();
  if (what == INVITE) {
    if (same) {  // it asks again because it did not hear the answer
      if (this->is_ == Call::TALKING)
        this->sign_(p, ACCEPT);
      return;
    }
    bool all = n > 0 && b[0] == 1, busy = this->is_ != Call::OFF;
    Answer todo = id == this->past_ || !this->what_to_do ? Answer::NEVER : this->what_to_do(all);
    if (busy || todo == Answer::NEVER) {
      uint32_t mine = this->call_;
      this->call_ = id;
      if (!all)
        this->sign_(p, REFUSE, busy ? 1 : 0);
      this->call_ = mine;
      if (!busy)
        this->past_ = id;
      return;
    }
    this->call_ = id;
    if (all) {
      this->set_(Call::HEARING, p);
    } else {
      if (todo == Answer::AT_ONCE) {
        this->is_ = Call::RINGING;
        this->with_ = p;
        this->accept();
      } else {
        this->set_(Call::RINGING, p);
      }
    }
    return;
  }
  if (!same)
    return;
  if (what == ACCEPT && this->is_ == Call::CALLING) {
    this->set_(Call::TALKING, p);
  } else if (what == REFUSE && this->is_ == Call::CALLING) {
    this->set_(Call::OFF, p, p.name + (n > 0 && b[0] == 1 ? " is busy" : " did not answer"));
  } else if (what == BYE && this->is_ != Call::TELLING) {
    this->set_(Call::OFF, p);
  } else if (this->is_ == Call::TALKING && ((what == SILENCE && !this->other_deaf_) || (what == SOUND && this->other_deaf_))) {
    this->other_deaf_ = what == SILENCE;
  } else if (what == SOUND && n == 2 * FRAME && (this->is_ == Call::TALKING || this->is_ == Call::HEARING)) {
    std::array<int16_t, FRAME> f;
    memcpy(f.data(), b, n);
    this->in_.push_back(f);
    if (this->in_.size() > MOST) {
      while (this->in_.size() > FIRST)
        this->in_.pop_front();
    }
  }
}

bool Kin::next(int16_t *out) {
  if (this->in_.empty())
    this->flows_ = false;
  if (!this->flows_ && this->in_.size() < FIRST)
    return false;
  this->flows_ = true;
  memcpy(out, this->in_.front().data(), 2 * FRAME);
  this->in_.pop_front();
  return true;
}

void Kin::say(const int16_t *s) {
  if (!this->speaks_)
    return;
  std::array<int16_t, FRAME> f;
  memcpy(f.data(), s, 2 * FRAME);
  std::lock_guard<std::mutex> l(this->said_lock_);
  if (this->said_.size() < 10)
    this->said_.push_back(f);
}

void Kin::loop() {
  if (this->fd_ < 0) {
    static uint32_t tried = 0;
    if (tried == 0 || millis() - tried > 5000) {
      tried = millis();
      this->open_();
    }
    return;
  }
  static uint8_t b[1500];
  for (int i = 0; i < 24; i++) {
    sockaddr_in from{};
    socklen_t l = sizeof(from);
    int n = recvfrom(this->fd_, b, sizeof(b), 0, reinterpret_cast<sockaddr *>(&from), &l);
    if (n <= 0)
      break;
    this->read_(b, n, from);
  }
  uint32_t now = millis();

  if (this->claiming_ > 0) {
    auto tell = [&](uint8_t what, const uint8_t *body, size_t n) {
      for (auto &p : this->peers_) {
        if (p.mic)
          this->send_(p, what, body, n);
      }
    };
    uint32_t on = now - this->claimed_;
    if (this->claiming_ == 1 || (this->claiming_ == 2 && on >= 40)) {  // the network loses one now and then
      uint8_t s[8];
      uint64_t bits;
      memcpy(&bits, &this->score_, 8);
      put64(s, bits);
      tell(CLAIM, s, 8);
      this->claiming_++;
    } else if (on >= WAIT) {
      bool best = true;
      for (auto c = this->claims_.begin(); c != this->claims_.end();) {
        if (int32_t(c->second.at - this->claimed_) < -1500) {
          c = this->claims_.erase(c);
          continue;
        }
        if (c->second.taken || c->second.score > this->score_ || (c->second.score == this->score_ && c->first < this->id))
          best = false;
        ++c;
      }
      if (best) {
        tell(TAKEN, nullptr, 0);
        tell(TAKEN, nullptr, 0);
      }
      this->claiming_ = 0;
      ESP_LOGI(TAG, "Several may have heard it: %s (%.1f dB)", best ? "this one answers" : "another one answers", this->score_);
      if (this->decided)
        this->decided(best);
    }
  }

  while (this->speaks_) {
    std::array<int16_t, FRAME> f;
    {
      std::lock_guard<std::mutex> l(this->said_lock_);
      if (this->said_.empty())
        break;
      f = this->said_.front();
      this->said_.pop_front();
    }
    uint8_t body[4 + 2 * FRAME];
    uint32_t id = htonl(this->call_);
    memcpy(body, &id, 4);
    memcpy(body + 4, f.data(), 2 * FRAME);
    if (!this->deaf || !this->deaf()) {
      for (auto &p : this->to_)
        this->send_(p, SOUND, body, sizeof(body));
    }
  }

  if (this->is_ == Call::OFF || now - this->asked_ < 500)
    return;
  this->asked_ = now;
  uint32_t on = now - this->since_, sign = now - this->sign_at_;
  switch (this->is_) {
    case Call::CALLING:
      on > PATIENT ? this->end_(this->with_.name + " did not answer") : this->invite_();
      break;
    case Call::RINGING:
      if (sign > LOST)
        this->end_("");
      break;
    case Call::TELLING:
      on > LONGEST ? this->end_("") : this->invite_();
      break;
    default:
      if (sign > LOST) {
        this->end_("The connection was lost");
      } else if (this->is_ == Call::TALKING && this->deaf && this->deaf()) {
        for (auto &p : this->to_)
          this->sign_(p, SILENCE);
      }
  }
}

}  // namespace esphome::igor
