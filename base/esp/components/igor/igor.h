#pragma once
// Igor on a microcontroller. ESPHome drives the parts and speaks to Home Assistant; this is what makes the
// device one of the house's: the same settings, lights, wake words, calls and page as on every other device.

#include "esphome/components/api/api_server.h"
#include "esphome/components/binary_sensor/binary_sensor.h"
#include "esphome/components/event/event.h"
#include "esphome/components/light/addressable_light.h"
#include "esphome/components/media_player/media_player.h"
#include "esphome/components/micro_wake_word/micro_wake_word.h"
#include "esphome/components/microphone/microphone.h"
#include "esphome/components/mixer/speaker/mixer_speaker.h"
#include "esphome/components/sendspin/sendspin_hub.h"
#include "esphome/components/sensor/sensor.h"
#include "esphome/components/speaker/speaker.h"
#include "esphome/components/text_sensor/text_sensor.h"
#include "esphome/components/time/real_time_clock.h"
#include "esphome/components/update/update_entity.h"
#include "esphome/components/voice_assistant/voice_assistant.h"
#include "esphome/core/component.h"
#include "esphome/core/helpers.h"

#include "hear.h"
#include "kin.h"
#include "ring.h"
#include "store.h"

#include <esp_http_server.h>
#include <freertos/FreeRTOS.h>
#include <freertos/semphr.h>

#include <atomic>
#include <cstdio>
#include <functional>
#include <map>
#include <memory>
#include <mutex>
#include <string>
#include <vector>

namespace esphome::igor {

class Meter;

/// printf into a string, for short ones.
template<typename... A> std::string print(const char *format, A... a) {
  char b[96];
  snprintf(b, sizeof(b), format, a...);
  return b;
}

/// A wake word of the owner's own, as it is kept.
struct Word {
  std::string id, phrase, sum;
  int slot{-1};
};

class Igor final : public Component {
 public:
  void setup() override;
  void loop() override;
  void dump_config() override;
  float get_setup_priority() const override { return setup_priority::LATE; }

  void set_device(const char *id, const char *model, const char *version) {
    this->device_ = id;
    this->model_ = model;
    this->version_ = version;
  }
  void set_settings(const uint8_t *b, size_t n) { this->list_ = b, this->list_size_ = n; }
  void set_page(const uint8_t *b, size_t n) { this->page_ = b, this->page_size_ = n; }
  void set_tunes(const uint8_t *b, size_t n) { this->tunes_ = b, this->tunes_size_ = n; }
  void set_microphone(microphone::Microphone *m) { this->mic_ = m; }
  void set_wake_words(micro_wake_word::MicroWakeWord *m) { this->mww_ = m; }
  void set_assistant(voice_assistant::VoiceAssistant *v) { this->va_ = v; }
  void set_player(media_player::MediaPlayer *p) { this->player_ = p; }
  void set_music(mixer_speaker::SourceSpeaker *s) { this->music_ = s; }
  void set_sounds(speaker::Speaker *s) { this->fx_ = s; }
  void set_meter(Meter *m) { this->meter_ = m; }
  void set_sync(sendspin_::SendspinHub *h) { this->sync_ = h; }
  void set_clock(time::RealTimeClock *c) { this->clock_ = c; }
  void set_slide(binary_sensor::BinarySensor *b) { this->slide_ = b; }
  void set_strip(light::LightState *s) { this->strip_ = s; }
  void set_event(event::Event *e) { this->event_ = e; }
  void set_text(const char *what, text_sensor::TextSensor *t) { this->texts_[what] = t; }
  void set_number(const char *what, sensor::Sensor *s) { this->numbers_[what] = s; }
  void set_update(update::UpdateEntity *u) { this->update_ = u; }
  void set_ring(light::LightState *s, class RingLight *r) { this->ring_state_ = s, this->ring_light_ = r; }
  void set_front(int first) { this->front_ = first; }

  // What the parts tell.
  void button(bool down);
  void act(const std::string &what);
  void heard(const std::string &phrase);
  void on_start();
  void on_listening();
  void on_thinking();
  void on_text(const std::string &said);
  void on_reply(const std::string &text);
  void on_error(const std::string &code, const std::string &message);
  void on_timer_finished() { this->ring(); }
  void on_volume(float v);
  /// Draws the lights; for an effect that calls it again and again.
  void draw(light::AddressableLight &it);

  void talk();
  void quiet();
  void ring();
  void call(const std::string &who);
  void hang_up() { this->kin.end(); }
  void install() { this->wants_ = true, this->wanted_ = millis(), this->versions_(); }
  bool ringing() const { return this->ringing_; }
  bool muted() const { return this->set.is("voice.mute") || (this->slide_ != nullptr && this->slide_->state); }
  bool night() const;
  /// Makes it night now, or day, until the settings would change it anyway.
  void night_now(bool on);
  const char *version() const { return this->version_; }

  Store set;
  Kin kin;

 protected:
  // The voice.
  void begin_(const std::string &phrase);
  void cancel_();
  void phase_(Phase p);
  void words_setup_();
  void words_apply_();
  void words_follow_();
  void offer_words_();
  void offer_peers_();
  std::string learn_(const std::string &id, const std::string &config, const uint8_t *model, size_t size);
  std::string forget_(const std::string &id);
  void start_word_(const Word &w);
  void timers_();
  void versions_();
  void hear_(const microphone::AudioCapture &c);

  // The sound.
  void effect_(const Sound &s) { this->effect_now_ = &s, this->effect_at_ = 0; }
  /// The sound that was chosen for a moment, or null.
  const Sound *tune_(const char *key);
  /// Plays it. At night it keeps still, if that was wished for, unless something went wrong.
  void chime_(const char *key);
  void sound_();
  void loud_();
  void duck_(bool on);

  void changed_(const std::string &key);
  void dress_();
  void called_();
  void every_second_();

  // The page.
  void serve_();
  static esp_err_t answer_(httpd_req_t *r);
  esp_err_t get_(httpd_req_t *r, const std::string &path);
  esp_err_t post_(httpd_req_t *r, const std::string &path);
  esp_err_t enter_(httpd_req_t *r);
  esp_err_t mine_(httpd_req_t *r, bool ask);
  esp_err_t state_(httpd_req_t *r, bool all);
  esp_err_t senses_(httpd_req_t *r);
  esp_err_t setting_(httpd_req_t *r);
  esp_err_t house_(httpd_req_t *r);
  esp_err_t record_(httpd_req_t *r);
  esp_err_t word_(httpd_req_t *r);
  esp_err_t renew_(httpd_req_t *r);
  bool known_(httpd_req_t *r);
  /// Has the main loop do something, and waits for it. False when it does not come to it.
  bool in_loop_(std::function<void()> f);

  const char *device_{""}, *model_{""}, *version_{""};
  const uint8_t *list_{nullptr}, *page_{nullptr};
  size_t list_size_{0}, page_size_{0};
  microphone::Microphone *mic_{nullptr};
  micro_wake_word::MicroWakeWord *mww_{nullptr};
  light::LightState *strip_{nullptr};
  voice_assistant::VoiceAssistant *va_{nullptr};
  media_player::MediaPlayer *player_{nullptr};
  mixer_speaker::SourceSpeaker *music_{nullptr};
  speaker::Speaker *fx_{nullptr};
  Meter *meter_{nullptr};
  sendspin_::SendspinHub *sync_{nullptr};
  time::RealTimeClock *clock_{nullptr};
  binary_sensor::BinarySensor *slide_{nullptr};
  event::Event *event_{nullptr};
  update::UpdateEntity *update_{nullptr};
  std::map<std::string, text_sensor::TextSensor *> texts_;
  std::map<std::string, sensor::Sensor *> numbers_;

  // A conversation.
  Phase is_{Phase::IDLE};
  uint32_t since_{0};
  bool wants_start_{false}, open_{false}, ours_{false}, announcing_{false};
  std::string phrase_, waiting_;
  uint32_t started_{0}, failed_{0};
  bool ringing_{false}, ducked_{false};
  uint32_t rings_{0};

  // The button.
  bool down_{false}, done_{false}, waits_{false}, hushed_{false};
  uint32_t next_{0}, pressed_{0};
  void press_(const char *kind, bool again = false);

  // Whose it is: somebody without the code shows it by holding the button, once it was asked.
  static constexpr uint32_t HELD = 5000, WAITS = 120000;
  uint32_t mine_till_{0}, mine_held_{0};
  bool mine_waits_{false}, mine_done_{false};
  bool forget_();
  std::string does_(const char *kind) const { return this->set.str((std::string("button.action.") + kind).c_str()); }
  void presses_();

  // The sound.
  const uint8_t *tunes_{nullptr};
  size_t tunes_size_{0};
  Sound beep_;
  std::map<std::string, std::pair<std::string, Sound>> chosen_;  // by the setting: which it is, and the sound
  bool step_{false};
  uint32_t stepped_{0};
  const Sound *effect_now_{nullptr}, *alarm_{nullptr};
  size_t effect_at_{0}, alarm_at_{0};
  std::array<int16_t, Kin::FRAME> frame_{};
  size_t frame_left_{0};
  bool playing_{false};
  uint32_t played_{0};
  float volume_{-1};

  // The lights.
  void show_ring_();
  light::LightState *ring_state_{nullptr};
  class RingLight *ring_light_{nullptr};
  Shine shine_;
  int front_{0};
  uint32_t shone_{0}, volume_till_{0}, here_till_{0};
  uint32_t ready_{0};  // when it could answer
  bool greeted_{false}, begun_{false};  // the start was heard; the ring is done with it

  // The microphone's task.
  Vivid vivid_;
  Past past_;
  bool hangs_{false};  // "stop" was heard in a call, and it is not yet clear whether it stood alone
  uint32_t hangs_at_{0};
  std::mutex past_lock_;
  std::atomic<float> voice_{0}, level_{0};
  std::array<int16_t, Kin::FRAME> near_{}, raw_{};
  size_t gathered_{0};
  std::atomic<bool> taking_{false};
  std::atomic<uint32_t> take_from_{0};
  int16_t *take_{nullptr};
  size_t take_want_{0}, take_have_{0};
  SemaphoreHandle_t take_done_{nullptr};
  bool take_stopped_{false};

  // The wake words.
  std::vector<Word> own_;
  std::vector<std::string> active_;
  uint32_t looked_{0};

  // The page, and versions.
  httpd_handle_t http_{nullptr};
  uint32_t alone_{0};  // seconds without a network
  std::string code_;
  std::vector<std::string> visitors_;
  std::mutex door_;
  int wrong_{0};
  uint32_t locked_{0};
  bool is_locked_{false};
  std::string latest_, news_, said_;
  std::atomic<bool> renewing_{false};
  bool wants_{false};
  uint32_t wanted_{0};
  double rise_{0}, sets_{0};
  bool night_by_itself_() const;
  bool timeless_() const;
  void hold_night_(bool on);
  void lend_();
  /// Takes Bluetooth back when it leaves too little memory for a spoken reply.
  void spare_();
  uint8_t tight_{0};  // seconds in a row with too little
  bool weighed_{false};  // it was logged how much is left
  bool forced_{false}, forced_to_{false}, night_held_{false};
  uint32_t second_{0}, away_{0};
  bool up_{false};
  std::mutex jobs_lock_;
  std::vector<std::function<void()>> jobs_;
  HighFrequencyLoopRequester fast_;
};

/// Passes sound on to another speaker, and knows how loud it is.
class Meter final : public speaker::Speaker, public Component {
 public:
  void set_to(speaker::Speaker *s) { this->to_ = s; }
  void setup() override {
    this->to_->add_audio_output_callback([this](uint32_t n, int64_t at) { this->audio_output_callback_.call(n, at); });
  }
  void loop() override { this->follow_(); }
  size_t play(const uint8_t *data, size_t length, TickType_t wait) override;
  size_t play(const uint8_t *data, size_t length) override { return this->play(data, length, 0); }
  void start() override {
    this->to_->set_audio_stream_info(this->audio_stream_info_);
    this->to_->start();
    this->follow_();
  }
  void stop() override { this->to_->stop(); }
  void finish() override { this->to_->finish(); }
  void drain() override { this->to_->drain(); }
  void set_pause_state(bool p) override { this->to_->set_pause_state(p); }
  bool get_pause_state() const override { return this->to_->get_pause_state(); }
  bool has_buffered_data() const override { return this->to_->has_buffered_data(); }
  void set_volume(float v) override {
    this->volume_ = v;
    this->to_->set_volume(v);
  }
  float get_volume() override { return this->to_->get_volume(); }
  void set_mute_state(bool m) override {
    this->mute_state_ = m;
    this->to_->set_mute_state(m);
  }
  bool get_mute_state() override { return this->to_->get_mute_state(); }
  /// 0 to 1, and back to 0 when nothing comes any more.
  float level() const { return millis() - this->at_ > 250 ? 0 : this->level_.load(); }

 protected:
  // The player begins the next reply only when this one says that it has played everything, so "idle" is passed on too:
  // the speaker behind it never stops, and without that word only the first reply after a start would be heard.
  bool has_unplayed_audio() const override { return !this->to_->is_played_out(); }
  void follow_() {
    this->state_ = this->to_->is_stopped()      ? speaker::STATE_STOPPED
                   : this->to_->is_played_out() ? speaker::STATE_IDLE
                   : this->to_->is_running()    ? speaker::STATE_RUNNING
                                                : speaker::STATE_STARTING;
  }
  speaker::Speaker *to_{nullptr};
  std::atomic<float> level_{0};
  std::atomic<uint32_t> at_{0};
};

/// The ring as a light of Home Assistant's: what it shows when nothing happens.
class RingLight final : public light::LightOutput {
 public:
  void set_parent(Igor *p) { this->parent_ = p; }
  void set_looks(std::vector<Option> o) { this->looks_ = std::move(o); }
  light::LightTraits get_traits() override {
    auto t = light::LightTraits();
    t.set_supported_color_modes({light::ColorMode::RGB});
    return t;
  }
  void write_state(light::LightState *state) override;

  Igor *parent_{nullptr};
  std::vector<Option> looks_;
  bool ready_{false};
};

class Renewal final : public update::UpdateEntity {
 public:
  void set_parent(Igor *p) { this->parent_ = p; }
  void perform(bool force) override { this->parent_->install(); }
  void check() override {}
  void say(const std::string &is, const std::string &latest, bool busy, const std::string &news) {
    this->update_info_.summary = is == latest ? "" : news;
    this->update_info_.release_url = "https://github.com/bruhautomation/igor/releases/tag/v" + latest;
    this->update_info_.title = "Igor";
    this->update_info_.current_version = is;
    this->update_info_.latest_version = latest;
    this->state_ = busy ? update::UPDATE_STATE_INSTALLING
                   : is == latest ? update::UPDATE_STATE_NO_UPDATE
                                  : update::UPDATE_STATE_AVAILABLE;
    this->publish_state();
  }

 protected:
  Igor *parent_{nullptr};
};

bool newer(const std::string &a, const std::string &b);
std::string sha256_hex(std::initializer_list<std::pair<const void *, size_t>> parts);

}  // namespace esphome::igor
