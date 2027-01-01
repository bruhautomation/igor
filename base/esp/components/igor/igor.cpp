#include "igor.h"

#include "esphome/components/api/api_server.h"
#include "esphome/components/network/util.h"
#include "esphome/components/wifi/wifi_component.h"
#include "esphome/core/application.h"
#include "esphome/core/log.h"
#include "esphome/core/preferences.h"

#include <esp_heap_caps.h>
#ifdef USE_ESP32_BLE
#include "esphome/components/esp32_ble/ble.h"
#endif
#include <esp_random.h>

#include <algorithm>
#include <cmath>
#include <cstdio>
#include <cstring>

namespace esphome::igor {

static const char *const TAG = "igor";
static constexpr uint32_t TWICE = 320, LONG = 550, REPEAT = 130, WIPE = 15000;

void Igor::setup() {
  this->set.open(this->list_, this->list_size_);
  char code[8];
  snprintf(code, sizeof(code), "%06u", unsigned(esp_random() % 1000000));
  this->code_ = code;
  if (this->texts_["code"] != nullptr)
    this->texts_["code"]->publish_state(this->code_);
  std::string v;
  this->night_held_ = nvs_load("night", v);
  this->forced_ = this->forced_to_ = this->night_held_ && this->set.str("night.by") == "hand";
  if (nvs_load("visitors", v)) {
    for (size_t i = 0; i + 48 <= v.size(); i += 49)
      this->visitors_.push_back(v.substr(i, 48));
  }

  this->set_timeout(8000, [this]() { this->lend_(); });  // once the Wi-Fi is there, which shares the antenna

  this->beep_ = bells(.42f, {{587.3f, 0, .09f, .22f}, {880, .085f, .12f, .24f}});

  this->kin.id = App.get_name().str();
  this->kin.load();
  this->kin.changed = [this]() { this->offer_peers_(); };
  this->kin.called = [this]() { this->called_(); };
  this->kin.deaf = [this]() { return this->muted(); };
  this->kin.decided = [this](bool mine) {
    if (mine)
      this->begin_(this->waiting_);
    this->waiting_.clear();
  };
  this->kin.what_to_do = [this](bool all) {
    if (this->ringing_ || this->is_ == Phase::LISTENING || this->is_ == Phase::THINKING ||
        (this->set.is("night.calls") && this->night()))
      return Answer::NEVER;
    if (all)
      return this->set.is("intercom.all") ? Answer::AT_ONCE : Answer::NEVER;
    std::string a = this->set.str("intercom.answer");
    return a == "ask" ? Answer::ASK : a == "auto" ? Answer::AT_ONCE : Answer::NEVER;
  };
  this->offer_peers_();
  this->words_setup_();
  this->mic_->add_data_callback([this](const microphone::AudioCapture &c) { this->hear_(c); });
  this->take_done_ = xSemaphoreCreateBinary();

  if (this->slide_ != nullptr) {
    this->slide_->add_on_state_callback([this](bool off) {
      if (off) {
        this->cancel_();
      }
      this->set.set("voice.mute", off);
      this->dress_();
    });
  }
  this->set.watch([this](const std::string &k) { this->changed_(k); });
  this->mic_->set_mute_state(this->muted());
  if (this->sync_ != nullptr)
    this->sync_->set_enabled(this->set.is("music.assistant"));
  this->texts_["intercom"]->publish_state("off");
  this->texts_["next_timer"]->publish_state("None");
  this->numbers_["timers"]->publish_state(0);
  this->versions_();
  this->loud_();
  this->dress_();
  this->show_ring_();
  if (this->strip_ != nullptr) {  // from here on draw() says what the lights show; without its effect they stay as they are
    auto call = this->strip_->make_call();
    call.set_state(true);
    call.set_brightness(1);
    call.set_rgb(1, 1, 1);
    call.set_effect("Igor");
    call.perform();
  }
  std::string was;
  if (nvs_load("renewed", was)) {
    this->said_ = was == this->version_ ? "failed: the new version did not start" : "done";
    nvs_save("renewed", "");
  }
}

void Igor::dump_config() {
  ESP_LOGCONFIG(TAG, "Igor %s on %s\n  Other devices: %u\n  Wake words of its own: %u", this->version_, this->model_,
                unsigned(this->kin.peers().size()), unsigned(this->own_.size()));
}

// ---- What changes ----

void Igor::changed_(const std::string &key) {
  if (key == "voice.mute") {
    if (this->slide_ != nullptr && this->slide_->state && !this->set.is("voice.mute")) {
      this->set.set("voice.mute", true);  // the slide on its side has the last word
      return;
    }
    this->mic_->set_mute_state(this->muted());
    if (this->muted() && (this->is_ == Phase::LISTENING || this->is_ == Phase::THINKING))
      this->cancel_();
    if (millis() > 20000)  // at the start it only finds out where the slide is
      this->chime_(this->muted() ? "sound.mute" : "sound.unmute");
  } else if (key == "voice.word" || key == "voice.word2" || key == "voice.sense") {
    this->words_apply_();
  } else if (key == "sound.level") {
    this->volume_till_ = millis() + 1500;
    this->loud_();
  } else if (key == "sound.ring") {
    this->loud_();
  } else if (key == "music.assistant" && this->sync_ != nullptr) {
    this->sync_->set_enabled(this->set.is("music.assistant"));
  }
  if (key == "bluetooth.lend")
    this->lend_();
  if (key == "night.by")
    this->hold_night_(false);
  if (key == "lights.on" || key.rfind("lights.idle", 0) == 0)
    this->show_ring_();
  if (key == "voice.mute" || key.rfind("lights.", 0) == 0 || key.rfind("night.", 0) == 0) {
    this->loud_();
    this->dress_();
  }
}

void Igor::lend_() {
#ifdef USE_ESP32_BLE
  if (this->set.is("bluetooth.lend"))
    esp32_ble::global_ble->enable();
  else
    esp32_ble::global_ble->disable();
#endif
}

// A reply needs a task that reads it, and the stack of that one has to be in the chip's own memory, in one piece
// (6 KB in ESPHome 2026.12). Bluetooth can leave less than that: then the device hears, answers, and is silent.
// Speaking is what it is for, so Bluetooth goes, and the setting says so.
void Igor::spare_() {
#ifdef USE_ESP32_BLE
  constexpr size_t PIECE = 8 * 1024;
  constexpr uint8_t LONG_ENOUGH = 10;
  if (!this->set.is("bluetooth.lend") || this->renewing_ || this->is_ != Phase::IDLE || this->ringing_ ||
      this->kin.state() != Call::OFF) {
    this->tight_ = 0;
    return;
  }
  size_t piece = heap_caps_get_largest_free_block(MALLOC_CAP_INTERNAL | MALLOC_CAP_8BIT);
  if (!this->weighed_ && millis() > 60000) {
    this->weighed_ = true;
    ESP_LOGI(TAG, "With Bluetooth on, %u bytes are free, %u of them in one piece",
             unsigned(heap_caps_get_free_size(MALLOC_CAP_INTERNAL | MALLOC_CAP_8BIT)), unsigned(piece));
  }
  if (piece >= PIECE) {
    this->tight_ = 0;
    return;
  }
  if (++this->tight_ < LONG_ENOUGH)
    return;
  this->tight_ = 0;
  ESP_LOGW(TAG, "Bluetooth goes off: it leaves %u bytes in one piece, too few to speak", unsigned(piece));
  this->set.set("bluetooth.lend", false);
#endif
}

// By hand it stays night over a restart too.
void Igor::hold_night_(bool on) {
  if (on != this->night_held_ && nvs_save("night", on ? "1" : ""))
    this->night_held_ = on;
}

void Igor::night_now(bool on) {
  this->forced_ = on != this->night_by_itself_();
  this->forced_to_ = on;
  this->hold_night_(on && this->set.str("night.by") == "hand");
  this->loud_();
  this->dress_();
}

bool Igor::night() const { return this->forced_ ? this->forced_to_ : this->night_by_itself_(); }

// Whether it is night depends on the time, and nobody has told it the time yet: then it starts without a sound.
bool Igor::timeless_() const {
  std::string by = this->set.str("night.by");
  return (by == "clock" || by == "sun") && (this->clock_ == nullptr || !this->clock_->now().is_valid());
}

bool Igor::night_by_itself_() const {
  std::string by = this->set.str("night.by");
  if (by == "hand")
    return false;
  if (by == "always")
    return true;
  if (this->clock_ == nullptr)
    return false;
  ESPTime t = this->clock_->now();
  if (!t.is_valid())
    return false;
  double a = this->set.num("night.from"), b = this->set.num("night.to"), m = t.hour * 60 + t.minute;
  if (by == "sun") {
    a = this->sets_;
    b = this->rise_;
    if (a == b) {  // nobody said yet
      a = 20 * 60;
      b = 7 * 60;
    }
  }
  return a <= b ? m >= a && m < b : m >= a || m < b;
}

void Igor::dress_() {
  Shine &s = this->shine_;
  Rgb main;
  this->set.color("lights.color", main);
  auto style = [&](const char *k) {
    Style y{this->set.str(k), main};
    this->set.color((std::string(k) + "_color").c_str(), y.color);
    return y;
  };
  std::string speed = this->set.str("lights.speed"), was = s.idle.show;
  s.muted = this->muted();
  s.color = main;
  s.bright = s.dim = 0;
  s.speed = speed == "slow" ? .5 : speed == "fast" ? 1.7 : 1;
  s.listen = style("lights.listen");
  s.think = style("lights.think");
  s.reply = style("lights.reply");
  s.ring = style("lights.ring");
  s.mute = style("lights.mute");
  s.idle = style("lights.idle");
  if (this->set.is("lights.on")) {
    s.bright = this->set.num("lights.bright") / 100;
    s.dim = this->set.num("lights.idle_bright") / 100;
    if (this->night()) {
      double most = this->set.num("lights.night") / 100;
      s.bright = std::min(s.bright, most);
      s.dim = std::min(s.dim, most);
    }
  }
  s.lost = !this->up_ && millis() - this->away_ > 4000 && this->set.is("lights.lost");
  Call c = this->kin.state();
  bool rings = this->ringing_ || c == Call::RINGING;
  Phase p = c == Call::CALLING                         ? Phase::THINKING
            : c == Call::TALKING || c == Call::TELLING ? Phase::LISTENING
            : c == Call::HEARING                       ? Phase::REPLYING
                                                       : this->is_;
  if (this->taking_)
    p = Phase::LISTENING;
  if (p != s.phase || rings != s.ringing || was != s.idle.show)
    this->shone_ = millis();
  s.phase = p;
  s.ringing = rings;
}

void Igor::show_ring_() {
  if (this->ring_state_ == nullptr || this->ring_light_ == nullptr)
    return;
  std::string is = this->set.str("lights.idle"), look = "None";
  for (auto &o : this->ring_light_->looks_) {
    if (o.value == is)
      look = o.name;
  }
  Rgb c;
  this->set.color("lights.color", c);
  this->set.color("lights.idle_color", c);
  auto call = this->ring_state_->make_call();
  call.set_state(is != "off" && this->set.is("lights.on"));
  if (is != "off" && this->set.is("lights.on")) {
    call.set_brightness(float(this->set.num("lights.idle_bright") / 100));
    call.set_rgb(c.c[0] / 255.f, c.c[1] / 255.f, c.c[2] / 255.f);
    call.set_effect(look);
  } else {
    call.set_transition_length(0);
  }
  this->ring_light_->ready_ = false;
  call.perform();
  this->ring_light_->ready_ = true;
}

void RingLight::write_state(light::LightState *state) {
  if (!this->ready_)
    return;
  Store &set = this->parent_->set;
  auto v = state->remote_values;
  bool on = v.is_on(), was = set.is("lights.on") && set.str("lights.idle") != "off";
  if (!on) {
    if (was)
      set.set("lights.idle", "off");
    return;
  }
  std::string is = "steady", look = state->get_effect_name().str();
  for (auto &o : this->looks_) {
    if (o.name == look)
      is = o.value;
  }
  float k = std::max({v.get_red(), v.get_green(), v.get_blue(), .01f});
  uint8_t c[3] = {uint8_t(std::lround(v.get_red() / k * 255)), uint8_t(std::lround(v.get_green() / k * 255)),
                  uint8_t(std::lround(v.get_blue() / k * 255))};
  Rgb now;
  set.color("lights.color", now);
  set.color("lights.idle_color", now);
  float most = std::max({now.c[0], now.c[1], now.c[2], uint8_t(1)});
  bool other = false;  // a color with a name keeps it
  for (int i = 0; i < 3; i++)
    other |= std::fabs(now.c[i] / most * 255 - c[i]) > 3;
  float bright = v.get_brightness() * 100;
  set.set("lights.on", true);
  if (std::fabs(bright - set.num("lights.idle_bright")) > 1)
    set.set("lights.idle_bright", double(bright));
  if (other)
    set.set("lights.idle_color", print("#%02x%02x%02x", c[0], c[1], c[2]).c_str());
  set.set("lights.idle", is.c_str());
}

void Igor::draw(light::AddressableLight &it) {
  static Rgb out[64];
  int n = std::min<int>(it.size(), 64);
  uint32_t now = millis();
  double level = 0, t = (now - this->shone_) / 1000.;
  double volume = int32_t(this->volume_till_ - now) > 0 ? this->set.num("sound.level") / 100 : -1;
  if (this->shine_.phase == Phase::LISTENING || this->shine_.phase == Phase::REPLYING)
    level = std::max<double>(this->voice_, this->meter_ == nullptr ? 0 : this->meter_->level());
  if (int32_t(this->here_till_ - now) > 0) {
    Shine s;
    s.ringing = true;
    s.bright = std::max(this->shine_.bright, .6);
    s.ring = Style{"rainbow", {}};
    ring_frame(s, -1, 2 * (now % 60000) / 1000., 0, out, n);
  } else if (this->down_ && now - this->pressed_ > 5000 && this->pressed_ != 0) {
    // Held on and on, it forgets everything: the ring fills up in red until then.
    double lit = double(now - this->pressed_ - 5000) / (WIPE - 5000) * n;
    for (int i = 0; i < n; i++)
      out[i] = i < lit ? Rgb{{120, 0, 0}} : Rgb{};
  } else {
    const Shine &s = this->shine_;
    if (!this->begun_) {  // the start ends for whatever there is to say
      double done = this->ready_ != 0 ? (now - this->ready_) / 1000. : now / 1000. - START_LONGEST;
      this->begun_ = done >= START_ENDS || volume >= 0 || s.phase != Phase::IDLE || s.ringing || s.muted || s.bright <= 0;
      if (!this->begun_)
        ring_start(s.color, s.bright, now / 1000., done, out, n);
    }
    if (this->begun_)
      ring_frame(s, volume, t, level, out, n);
  }
  for (int i = 0; i < n; i++)
    it[(this->front_ + i) % n] = Color(out[i].c[0], out[i].c[1], out[i].c[2]);
}

// ---- The button ----

void Igor::press_(const char *kind, bool again) {
  if (this->hushed_)
    return;
  if (this->event_ != nullptr && !again)
    this->event_->trigger(kind);
  this->act(this->does_(kind));
}

// forget_ lets go of Home Assistant, so that it can be added again. The settings stay.
bool Igor::forget_() {
  ESP_LOGI(TAG, "The device forgot its Home Assistant, and can be added again");
  return api::global_api_server != nullptr && api::global_api_server->clear_noise_psk(true);
}

void Igor::button(bool down) {
  uint32_t now = millis();
  if (!down && this->mine_held_ != 0) {
    this->mine_held_ = 0;
    return;
  }
  if (down && this->mine_waits_ && !this->ringing_) {
    this->mine_held_ = now | 1;
    return;
  }
  if (down) {
    this->pressed_ = now;
    // While something rings, any button is the one that stops it.
    if ((this->hushed_ = this->ringing_))
      this->quiet();
  }
  bool twice = this->does_("double") != "nothing";
  std::string hold = this->does_("hold");
  if (down && !this->down_ && this->waits_) {
    this->down_ = this->done_ = true;
    this->waits_ = false;
    this->press_("double");
  } else if (down && !this->down_) {
    this->down_ = true;
    this->waits_ = this->done_ = false;
    this->next_ = now + LONG;
    if (hold == "repeat" || (hold == "nothing" && !twice)) {
      this->press_("press");
      this->done_ = hold != "repeat";
    }
  } else if (!down && this->down_) {
    this->down_ = false;
    if (this->done_ || hold == "repeat")
      return;
    if (twice) {
      this->waits_ = true;
      this->next_ = now + TWICE;
      return;
    }
    this->press_("press");
  }
}

void Igor::presses_() {
  uint32_t now = millis();
  if (this->mine_waits_) {
    if (this->mine_held_ != 0 && now - this->mine_held_ > HELD) {
      this->mine_done_ = this->forget_();
      this->mine_waits_ = false;
    } else if (int32_t(now - this->mine_till_) > 0) {
      this->mine_waits_ = false;
    }
    if (!this->mine_waits_)
      this->here_till_ = now;
  }
  if (this->down_ && now - this->pressed_ > WIPE) {
    ESP_LOGW(TAG, "It was asked to forget everything");
    this->set.forget();
    global_preferences->reset();
    App.safe_reboot();
    return;
  }
  if (!(this->waits_ || (this->down_ && !this->done_)) || int32_t(now - this->next_) < 0)
    return;
  std::string hold = this->does_("hold");
  if (this->waits_) {
    this->waits_ = false;
    this->press_("press");
  } else if (hold == "repeat") {
    this->next_ = now + REPEAT;
    this->press_("press", true);
  } else if (hold != "nothing") {
    this->done_ = true;
    this->press_("hold");
  } else {
    this->next_ = now + 3600000;  // it is still a press, when it comes up
  }
}

void Igor::act(const std::string &what) {
  Call c = this->kin.state();
  bool calls = what == "talk" || what == "intercom" || what == "broadcast";
  if (calls && c != Call::OFF) {
    c == Call::RINGING ? this->kin.accept() : this->kin.end();
  } else if (what == "talk") {
    this->talk();
  } else if (what == "intercom") {
    this->call(this->set.str("intercom.to"));
  } else if (what == "broadcast") {
    this->call("everyone");
  } else if (what == "mute") {
    this->set.set("voice.mute", !this->set.is("voice.mute"));
  } else if (what == "volume-up" || what == "volume-down") {
    double v = this->set.num("sound.level") + (what == "volume-up" ? 5 : -5);
    this->volume_till_ = millis() + 1500;
    this->set.set("sound.level", std::min(std::max(v, 0.), 100.));
    this->step_ = true;
  } else if (what == "play") {
    this->player_->make_call().set_command(media_player::MEDIA_PLAYER_COMMAND_TOGGLE).perform();
  } else if (what == "stop") {
    this->quiet();
    this->cancel_();
    this->player_->make_call().set_command(media_player::MEDIA_PLAYER_COMMAND_STOP).perform();
  } else if (what == "restart") {
    this->set.save();
    App.safe_reboot();
  }
}

// ---- The voice ----

void Igor::phase_(Phase p) {
  if (this->is_ != p) {
    this->is_ = p;
    this->since_ = millis();
  }
  this->dress_();
}

void Igor::talk() {
  if (this->is_ == Phase::LISTENING || this->is_ == Phase::THINKING || this->taking_) {
    this->cancel_();
    return;
  }
  this->begin_("");
}

void Igor::heard(const std::string &phrase) {
  if (this->muted() || this->taking_)
    return;
  bool stop = strcasecmp(phrase.c_str(), "stop") == 0;
  if (this->ringing_) {
    this->quiet();
    if (stop)
      this->cancel_();
  }
  if (stop) {
    if (this->is_ == Phase::REPLYING) {
      this->cancel_();
    } else if (this->kin.state() != Call::OFF && this->set.is("intercom.stop")) {
      if (this->kin.state() < Call::TALKING) {
        this->kin.end();
      } else {
        this->hangs_ = true;
        this->hangs_at_ = millis();
      }
    }
    return;
  }
  if (this->is_ == Phase::LISTENING || this->is_ == Phase::THINKING || this->kin.state() != Call::OFF ||
      this->wants_start_ || !this->waiting_.empty())
    return;
  double score;
  {
    std::lock_guard<std::mutex> l(this->past_lock_);
    score = this->past_.score();
  }
  ESP_LOGI(TAG, "Heard the wake word: %s", phrase.c_str());
  if (this->is_ != Phase::REPLYING && this->set.is("voice.one") && this->kin.claim(score)) {
    this->waiting_ = phrase;
    return;
  }
  this->begin_(phrase);
}

void Igor::begin_(const std::string &phrase) {
  if (this->muted())
    return;
  if (!this->up_) {
    this->chime_("sound.sorry");
    this->failed_ = millis();
    this->phase_(Phase::FAILED);
    return;
  }
  this->player_->make_call().set_command(media_player::MEDIA_PLAYER_COMMAND_STOP).set_announcement(true).perform();
  if (this->va_->is_running())
    this->va_->request_stop();
  this->phrase_ = phrase;
  this->wants_start_ = true;
  this->started_ = millis();
  this->duck_(true);
  if (this->set.is("voice.sound"))
    this->chime_("sound.heard");
  this->phase_(Phase::LISTENING);
}

void Igor::cancel_() {
  this->wants_start_ = this->open_ = this->ours_ = false;
  this->waiting_.clear();
  if (this->taking_)
    this->take_stopped_ = true, this->taking_ = false, xSemaphoreGive(this->take_done_);
  if (this->va_->is_running())
    this->va_->request_stop();
  if (this->is_ == Phase::REPLYING || this->player_->state == media_player::MEDIA_PLAYER_STATE_ANNOUNCING)
    this->player_->make_call().set_command(media_player::MEDIA_PLAYER_COMMAND_STOP).set_announcement(true).perform();
  this->duck_(false);
  this->phase_(Phase::IDLE);
}

void Igor::on_start() {
  if (this->ours_) {
    this->ours_ = false;
    this->open_ = true;
    return;
  }
  // It goes on by itself: the answer was a question, or Home Assistant asked something.
  if (this->open_ && !this->set.is("voice.follow")) {
    this->defer([this]() { this->cancel_(); });
    return;
  }
  this->open_ = true;
  this->started_ = millis();
  this->duck_(true);
  this->phase_(Phase::LISTENING);
}

void Igor::on_listening() { this->phase_(Phase::LISTENING); }

void Igor::on_thinking() {
  if (this->is_ == Phase::LISTENING)
    this->phase_(Phase::THINKING);
}

void Igor::on_text(const std::string &said) {
  this->texts_["last_heard"]->publish_state(said);
  std::string who;
  if (this->set.is("intercom.words") && asked(said, who)) {
    bool known = who.empty() || who == "everyone";
    if (who.empty())
      who = this->set.str("intercom.to");
    if (!known) {
      for (auto by : {&Peer::name, &Peer::room}) {
        for (auto &p : this->kin.peers()) {
          if (!known && p.speaker && same_name(who, p.*by)) {
            who = p.id;
            known = true;
          }
        }
      }
    }
    if (known) {  // it was for this device, not for Home Assistant
      this->defer([this]() { this->cancel_(); });
      this->set_timeout("call", 400, [this, who]() { this->call(who); });
      return;
    }
  }
  this->phase_(Phase::THINKING);
  if (this->set.is("voice.sound"))
    this->chime_("sound.done");
}

void Igor::on_reply(const std::string &text) {
  if (!text.empty())
    this->texts_["last_reply"]->publish_state(text.substr(0, 250));
  this->phase_(Phase::REPLYING);
}

void Igor::on_error(const std::string &code, const std::string &message) {
  if (code == "duplicate_wake_up_detected" || code == "wake-word-timeout" || this->is_ == Phase::IDLE)
    return;
  ESP_LOGW(TAG, "The conversation ended: %s %s", code.c_str(), message.c_str());
  this->chime_("sound.sorry");
  this->failed_ = millis();
  this->phase_(Phase::FAILED);
}

void Igor::ring() {
  this->ringing_ = true;
  this->rings_ = millis();
  this->alarm_ = this->tune_("sound.timer");
  this->alarm_at_ = 0;
  this->duck_(true);
  this->loud_();
  this->dress_();
}

void Igor::quiet() {
  if (!this->ringing_)
    return;
  this->ringing_ = false;
  this->alarm_ = nullptr;
  if (this->fx_ != nullptr)
    this->fx_->stop();
  this->duck_(false);
  this->loud_();
  this->dress_();
}

void Igor::timers_() {
  int n = 0;
  const voice_assistant::Timer *next = nullptr;
  for (auto &t : this->va_->get_timers()) {
    n++;
    if (t.is_active && (next == nullptr || t.seconds_left < next->seconds_left))
      next = &t;
  }
  auto *count = this->numbers_["timers"];
  if (count->state != n)
    count->publish_state(n);
  std::string s = "None";
  if (next != nullptr) {
    uint32_t left = next->seconds_left;
    char b[24];
    left >= 3600 ? snprintf(b, sizeof(b), "%u:%02u:%02u", unsigned(left / 3600), unsigned(left / 60 % 60), unsigned(left % 60))
                 : snprintf(b, sizeof(b), "%u:%02u", unsigned(left / 60), unsigned(left % 60));
    s = next->name.empty() ? b : next->name + " " + b;
  }
  auto *text = this->texts_["next_timer"];
  if (text->state != s && (next == nullptr || next->seconds_left % 5 == 0 || text->state == "None"))
    text->publish_state(s);
}

// ---- Calls ----

void Igor::call(const std::string &who) {
  const Peer *p = this->kin.find(who);
  bool all = who == "everyone";
  if ((all && (this->muted() || this->kin.peers().empty())) || (!all && p == nullptr)) {
    ESP_LOGI(TAG, "The intercom did not begin");
    this->chime_("sound.sorry");
    return;
  }
  this->cancel_();
  if (all) {
    this->kin.everyone();
  } else {
    Peer q = *p;
    this->kin.start(q);
  }
}

void Igor::called_() {
  Call c = this->kin.state();
  this->frame_left_ = 0;
  if (!this->ringing_)
    this->alarm_ = nullptr;
  if (c == Call::RINGING) {
    this->alarm_ = this->tune_("sound.call");
    this->alarm_at_ = 0;
  } else if (c == Call::HEARING || c == Call::TALKING) {
    this->chime_("sound.open");
  } else if (c == Call::OFF) {
    if (this->fx_ != nullptr)
      this->fx_->stop();
    this->chime_("sound.close");
  }
  this->duck_(c != Call::OFF);
  this->hangs_ = false;
  this->words_follow_();
  c == Call::OFF ? this->fast_.stop() : this->fast_.start();
  static const char *const NAMES[] = {"off", "calling", "ringing", "talking", "telling", "hearing"};
  std::string s = NAMES[int(c)];
  if (c != Call::OFF && !this->kin.with().name.empty())
    s += ": " + this->kin.with().name;
  this->texts_["intercom"]->publish_state(s);
  this->dress_();
}

void Igor::offer_peers_() {
  std::vector<Option> o{{"everyone", "Everyone"}};
  for (auto &p : this->kin.peers()) {
    if (p.speaker)
      o.push_back({p.id, p.name});
  }
  this->set.offer("intercom.to", std::move(o));
}

// ---- The sound ----

const Sound *Igor::tune_(const char *key) {
  std::string id = this->set.str(key);
  if (id == "theme")
    id = this->set.str("sound.theme") + (key + 5);
  std::replace(id.begin(), id.end(), '.', '-');  // "sound.step" of the theme "felt" is "felt-step"
  auto &c = this->chosen_[key];
  if (c.first != id) {
    if (this->effect_now_ == &c.second)
      this->effect_now_ = nullptr;
    if (this->alarm_ == &c.second)
      this->alarm_ = nullptr;
    c.second = unpack(this->tunes_, this->tunes_size_, id);
    c.first = id;
  }
  return c.second.empty() ? nullptr : &c.second;
}

void Igor::chime_(const char *key) {
  // After a power cut at night nobody wants to hear that it is there again.
  if ((strcmp(key, "sound.start") == 0 || (strcmp(key, "sound.sorry") != 0 && this->set.is("night.quiet"))) && this->night())
    return;
  if (const Sound *s = this->tune_(key))
    this->effect_(*s);
}

void Igor::loud_() {
  double v = this->set.num("sound.level");
  if (this->ringing_) {
    v = this->set.num("sound.ring");
  } else if (this->night()) {
    v = std::min(v, this->set.num("night.volume"));
  }
  float to = float(v / 100);
  if (std::fabs(to - this->volume_) < .001f)
    return;
  this->volume_ = to;
  this->player_->make_call().set_volume(to).perform();
}

void Igor::on_volume(float v) {
  // Only what somebody else set is news.
  if (this->volume_ < 0 || std::fabs(v - this->volume_) < .004f)
    return;
  this->volume_ = v;
  if (!this->ringing_)
    this->set.set("sound.level", double(std::lround(v * 100)));
}

void Igor::duck_(bool on) {
  on = on || this->ringing_ || this->kin.state() != Call::OFF;
  if (on == this->ducked_ || this->music_ == nullptr)
    return;
  this->ducked_ = on;
  double part = this->set.num("sound.duck") / 100;
  int db = part <= .003 ? 50 : int(std::lround(-20 * std::log10(part)));
  this->music_->apply_ducking(on ? uint8_t(std::min(db, 50)) : 0, on ? 0 : 16000 * 3);
}

void Igor::sound_() {
  if (this->fx_ == nullptr)
    return;
  // The dial turns faster than sounds end: one for now and then, and one for where it stopped.
  if (this->step_ && passed(millis(), this->stepped_, 90)) {
    this->step_ = false;
    this->stepped_ = millis();
    if (this->alarm_ == nullptr)
      this->chime_("sound.step");
  }
  Call c = this->kin.state();
  bool call = c == Call::TALKING || c == Call::HEARING;
  if (!this->effect_now_ && !this->alarm_ && !call) {
    if (this->playing_ && millis() - this->played_ > 400) {
      this->fx_->finish();
      this->playing_ = false;
    }
    return;
  }
  if (!this->playing_) {
    this->fx_->set_audio_stream_info(audio::AudioStreamInfo(16, 1, 16000));
    this->fx_->start();
    this->playing_ = true;
  }
  this->played_ = millis();
  for (int i = 0; i < 6; i++) {
    const int16_t *from;
    size_t n;
    if (this->effect_now_ != nullptr) {
      from = this->effect_now_->data() + this->effect_at_;
      n = this->effect_now_->size() - this->effect_at_;
    } else if (call) {
      if (this->frame_left_ == 0) {
        if (!this->kin.next(this->frame_.data()))
          return;
        this->frame_left_ = Kin::FRAME;
      }
      from = this->frame_.data() + Kin::FRAME - this->frame_left_;
      n = this->frame_left_;
    } else if (this->alarm_ != nullptr) {
      from = this->alarm_->data() + this->alarm_at_;
      n = this->alarm_->size() - this->alarm_at_;
    } else {
      return;
    }
    size_t took = this->fx_->play(reinterpret_cast<const uint8_t *>(from), std::min<size_t>(n, 512) * 2, 0) / 2;
    if (took == 0)
      return;
    if (this->effect_now_ != nullptr) {
      if ((this->effect_at_ += took) >= this->effect_now_->size())
        this->effect_now_ = nullptr;
    } else if (call) {
      this->frame_left_ -= took;
    } else if ((this->alarm_at_ += took) >= this->alarm_->size()) {
      this->alarm_at_ = 0;
    }
  }
}

size_t Meter::play(const uint8_t *data, size_t length, TickType_t wait) {
  if (this->is_stopped())
    this->start();
  size_t n = this->to_->play(data, length, wait);
  if (n > 0 && this->audio_stream_info_.get_bits_per_sample() == 16) {
    auto *s = reinterpret_cast<const int16_t *>(data);
    double sum = 0;
    size_t of = 0;
    for (size_t i = 0; i < n / 2; i += 4, of++)
      sum += double(s[i]) * s[i];
    float is = std::min(float(std::sqrt(sum / std::max<size_t>(of, 1)) / 6000), 1.f), was = this->level_;
    this->level_ = was + (is - was) * (is > was ? .5f : .25f);
    this->at_ = millis();
  }
  return n;
}

/// Runs in the microphone's task. The first channel has the speaker's own sound taken out and is evened out; the
/// second is only cleaned, and is what the wake words are heard in.
void Igor::hear_(const microphone::AudioCapture &c) {
  int bytes = c.stream_info.get_bits_per_sample() / 8, channels = c.stream_info.get_channels();
  if (bytes < 2 || channels < 1)
    return;
  size_t frames = c.data.size() / (bytes * channels);
  const uint8_t *d = c.data.data();
  auto at = [&](size_t f, int ch) {
    const uint8_t *p = d + (f * channels + ch) * bytes + bytes - 2;
    return int16_t(p[0] | p[1] << 8);
  };
  for (size_t f = 0; f < frames; f++) {
    this->near_[this->gathered_] = at(f, 0);
    // The gain that the wake words are listened to with, taken before the cut to 16 bits.
    const uint8_t *p = d + (f * channels + channels - 1) * bytes;
    int32_t v = 0;
    memcpy(reinterpret_cast<uint8_t *>(&v) + 4 - bytes, p, bytes);
    v = int32_t(std::min<int64_t>(std::max<int64_t>(int64_t(v) * 4, INT32_MIN), INT32_MAX)) >> 16;
    this->raw_[this->gathered_] = int16_t(v);
    if (++this->gathered_ < Kin::FRAME)
      continue;
    this->gathered_ = 0;
    double sum = 0;
    for (int16_t s : this->raw_)
      sum += double(s) * s;
    double rms = std::sqrt(sum / Kin::FRAME);
    this->voice_ = float(this->vivid_.hear(rms));
    this->level_ = this->level_ + (std::min(float(rms / 4000), 1.f) - this->level_) * .4f;
    {
      std::lock_guard<std::mutex> l(this->past_lock_);
      this->past_.add(float(rms));
    }
    this->kin.say(this->near_.data());
    if (this->taking_ && int32_t(millis() - this->take_from_) >= 0) {
      size_t n = std::min<size_t>(Kin::FRAME, this->take_want_ - this->take_have_);
      memcpy(this->take_ + this->take_have_, this->raw_.data(), 2 * n);
      if ((this->take_have_ += n) >= this->take_want_) {
        this->taking_ = false;
        xSemaphoreGive(this->take_done_);
      }
    }
  }
}

// ---- Again and again ----

void Igor::loop() {
  std::vector<std::function<void()>> jobs;
  {
    std::lock_guard<std::mutex> l(this->jobs_lock_);
    jobs.swap(this->jobs_);
  }
  for (auto &f : jobs)
    f();
  uint32_t now = millis();
  this->presses_();
  this->kin.loop();
  this->sound_();
  this->set.tick(now);

  bool up = api::global_api_server != nullptr && api::global_api_server->is_connected();
  if (up != this->up_) {
    this->up_ = up;
    this->away_ = now;
    this->dress_();
  }
  // It can answer once Home Assistant is there; one that nobody has added yet waits for that no longer.
  if (this->ready_ == 0 && (up || (now > 20000 && network::is_connected()))) {
    this->ready_ = now;
    this->greeted_ = now > START_LONGEST * 1000;
  }
  if (this->ready_ != 0 && !this->greeted_ && passed(now, this->ready_, uint32_t(START_SOUND * 1000))) {
    this->greeted_ = true;
    if (!this->ringing_ && this->is_ == Phase::IDLE && !this->timeless_())
      this->chime_("sound.start");
  }
  if (this->wants_start_ && !this->va_->is_running()) {
    this->wants_start_ = false;
    this->ours_ = true;
    if (!this->phrase_.empty())
      this->va_->set_wake_word(this->phrase_);
    this->va_->request_start(false, true);
    this->started_ = now;
  }
  bool speaks = this->player_->state == media_player::MEDIA_PLAYER_STATE_ANNOUNCING;
  if (this->is_ == Phase::IDLE && speaks && !this->open_) {  // Home Assistant says something
    this->announcing_ = true;
    this->duck_(true);
    this->phase_(Phase::REPLYING);
  } else if (this->announcing_ && !speaks) {
    this->announcing_ = false;
    if (this->is_ == Phase::REPLYING && !this->va_->is_running()) {
      this->duck_(false);
      this->phase_(Phase::IDLE);
    }
  }
  if (!this->announcing_ && !this->wants_start_ && passed(now, this->started_, 700) && !this->va_->is_running() && !speaks &&
      (this->open_ || this->ours_ || (this->is_ != Phase::IDLE && this->is_ != Phase::FAILED))) {
    this->open_ = this->ours_ = false;
    if (this->is_ != Phase::FAILED) {
      this->duck_(false);
      this->phase_(Phase::IDLE);
    }
  }
  if (this->hangs_ && passed(now, this->hangs_at_, Past::AFTER * 20)) {
    this->hangs_ = false;
    bool alone;
    {
      std::lock_guard<std::mutex> l(this->past_lock_);
      alone = this->past_.alone();
    }
    if (alone)
      this->kin.end();
  }
  if (this->is_ == Phase::LISTENING && passed(now, this->since_, 20000))
    this->cancel_();
  if (this->is_ == Phase::THINKING && passed(now, this->since_, 45000))
    this->on_error("timeout", "Home Assistant took too long");
  if (this->is_ == Phase::FAILED && passed(now, this->failed_, 1500)) {
    this->open_ = this->ours_ = false;
    this->duck_(false);
    this->phase_(Phase::IDLE);
  }
  if (this->ringing_ && passed(now, this->rings_, 600000))  // nobody is there
    this->quiet();
  if (now - this->second_ >= 1000) {
    this->second_ = now;
    this->every_second_();
  }
}

void Igor::every_second_() {
  static uint8_t n = 0;
  this->timers_();
  this->words_follow_();
  this->spare_();
  if (this->forced_ && this->night_by_itself_() == this->forced_to_)
    this->forced_ = false;
  this->loud_();
  this->dress_();
  // Without a network the page makes room, long before the device opens one of its own: the page
  // for choosing a Wi-Fi needs the same port. By then nobody waits for an answer any more, which stopping needs.
  this->alone_ = network::is_connected() ? 0 : this->alone_ + 1;
  if (this->http_ == nullptr && this->alone_ == 0) {
    this->serve_();
  } else if (this->http_ != nullptr && this->alone_ >= 40) {
    httpd_stop(this->http_);
    this->http_ = nullptr;
  }
  if (this->wants_ && millis() - this->wanted_ > 600000) {
    this->wants_ = false;
    this->versions_();
  }
  if (n++ % 30 != 5 && !this->texts_["ip"]->state.empty())
    return;
  for (auto &ip : network::get_ip_addresses()) {
    if (ip.is_set() && ip.is_ip4()) {
      char b[network::IP_ADDRESS_BUFFER_SIZE];
      std::string s = ip.str_to(b);
      if (s != "0.0.0.0" && this->texts_["ip"]->state != s) {
        this->texts_["ip"]->publish_state(s);
        ESP_LOGI(TAG, "Its page is at http://%s", s.c_str());
      }
      break;
    }
  }
}

bool newer(const std::string &a, const std::string &b) {
  int x[3]{}, y[3]{};
  if (sscanf(a.c_str(), "%d.%d.%d", x, x + 1, x + 2) != 3)
    return false;
  sscanf(b.c_str(), "%d.%d.%d", y, y + 1, y + 2);
  for (int i = 0; i < 3; i++) {
    if (x[i] != y[i])
      return x[i] > y[i];
  }
  return false;
}

void Igor::versions_() {
  if (this->update_ == nullptr)
    return;
  bool there = newer(this->latest_, this->version_);
  static_cast<Renewal *>(this->update_)
      ->say(this->version_, there ? this->latest_ : this->version_, there && this->wants_, this->news_);
}

}  // namespace esphome::igor
