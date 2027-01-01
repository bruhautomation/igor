#include "igor.h"

#include "esphome/core/log.h"

#include <esp_partition.h>

#include <algorithm>
#include <cmath>
#include <cstring>

// Wake words: which are listened to, and those the owner made. Such a model lies in the partition "words", one
// to a slot, behind a page that says what it is. That page is written last, so half a model is none.

namespace esphome::igor {

static const char *const TAG = "igor.words";
static constexpr uint32_t MAGIC = 0x31574749;
static constexpr size_t SLOT = 256 * 1024, HEAD = 4096;

struct Head {
  uint32_t magic, model, config;
  char id[44], sum[20];
};
static constexpr size_t CONFIG = HEAD - sizeof(Head) - 4;

static const esp_partition_t *place() {
  static const esp_partition_t *p = esp_partition_find_first(ESP_PARTITION_TYPE_DATA, ESP_PARTITION_SUBTYPE_ANY, "words");
  return p;
}

struct How {
  std::string phrase;
  double cutoff;
  size_t window, arena;
};

/// What a description says of a model. It may be in "micro", or beside the rest.
static bool read_how(const std::string &config, const std::string &id, How &h) {
  JsonDocument d(SpiRam::get());
  if (deserializeJson(d, config) != DeserializationError::Ok || !d.is<JsonObject>())
    return false;
  JsonObjectConst m = d["micro"].is<JsonObjectConst>() ? d["micro"] : d.as<JsonObjectConst>();
  h.phrase = d["wake_word"] | "";
  if (h.phrase.empty()) {
    h.phrase = id;
    std::replace(h.phrase.begin(), h.phrase.end(), '_', ' ');
  }
  h.cutoff = m["probability_cutoff"] | .95;
  h.window = m["sliding_window_size"] | 5;
  h.arena = m["tensor_arena_size"] | 90000;
  return (m["feature_step_size"] | 10) == 10 && h.cutoff > 0 && h.cutoff <= 1 && h.window > 0 && h.window <= 100 &&
         h.arena <= 400000;
}

void Igor::words_setup_() {
  const esp_partition_t *p = place();
  if (p != nullptr) {
    for (int i = 0; i < int(p->size / SLOT); i++) {
      Head h;
      if (esp_partition_read(p, i * SLOT, &h, sizeof(h)) != ESP_OK || h.magic != MAGIC || h.config > CONFIG ||
          h.model > SLOT - HEAD)
        continue;
      h.id[sizeof(h.id) - 1] = h.sum[sizeof(h.sum) - 1] = 0;
      Word w{h.id, "", h.sum, i};
      this->start_word_(w);
    }
  }
  this->offer_words_();
  this->words_apply_();
  this->mww_->start();
}

/// Reads a kept wake word and has it listened to.
void Igor::start_word_(const Word &word) {
  const esp_partition_t *p = place();
  Head h;
  if (p == nullptr || esp_partition_read(p, word.slot * SLOT, &h, sizeof(h)) != ESP_OK)
    return;
  std::string config(h.config, 0);
  How how;
  auto data = std::make_shared<micro_wake_word::ModelData>();
  if (esp_partition_read(p, word.slot * SLOT + sizeof(h), config.data(), h.config) != ESP_OK ||
      !read_how(config, word.id, how) || !data->allocate(h.model) ||
      esp_partition_read(p, word.slot * SLOT + HEAD, data->get_write_pointer(), h.model) != ESP_OK ||
      !data->validate_and_mark_ready()) {
    ESP_LOGW(TAG, "The wake word %s cannot be used", word.id.c_str());
    return;
  }
  Word w = word;
  w.phrase = how.phrase;
  if (this->mww_->get_model_by_id(w.id) == nullptr &&
      this->mww_->add_runtime_model(std::make_unique<micro_wake_word::WakeWordModel>(
          w.id, data, uint8_t(std::lround(how.cutoff * 255)), how.window, how.phrase, std::vector<std::string>{"en"}, how.arena)))
    this->own_.push_back(w);
}

void Igor::offer_words_() {
  std::vector<Option> o, two{{"", "None"}};
  for (auto *m : this->mww_->get_wake_words()) {
    if (!m->get_internal_only())
      o.push_back({m->get_id(), m->get_wake_word()});
  }
  two.insert(two.end(), o.begin(), o.end());
  this->set.offer("voice.word", o);
  this->set.offer("voice.word2", two);
  if (std::none_of(o.begin(), o.end(), [this](const Option &q) { return q.value == this->set.str("voice.word"); }))
    this->set.set("voice.word", "hey_igor");
  std::string second = this->set.str("voice.word2");
  if (std::none_of(two.begin(), two.end(), [&](const Option &q) { return q.value == second; }))
    this->set.set("voice.word2", "");
}

/// Has the models follow the settings.
void Igor::words_apply_() {
  std::string sense = this->set.str("voice.sense"), one = this->set.str("voice.word"), two = this->set.str("voice.word2");
  double k = sense == "low" ? .5 : sense == "high" ? 2.2 : 1;
  this->active_.clear();
  for (auto *m : this->mww_->get_wake_words()) {
    if (m->get_internal_only())
      continue;
    double c = std::max(1 - (1 - m->get_default_probability_cutoff() / 255.) * k, .5);
    m->set_probability_cutoff(uint8_t(std::lround(c * 255)));
    bool want = m->get_id() == one || m->get_id() == two;
    if (want != m->is_enabled())
      want ? m->enable() : m->disable();
    if (want)
      this->active_.push_back(m->get_id());
  }
}

/// Home Assistant chooses wake words by turning models on and off: then the settings follow. And "stop" is only
/// listened for while there is something to stop.
void Igor::words_follow_() {
  bool stops = this->ringing_ || this->is_ == Phase::REPLYING ||
               (this->kin.state() != Call::OFF && this->set.is("intercom.stop"));
  std::vector<std::string> on;
  for (auto *m : this->mww_->get_wake_words()) {
    if (m->get_internal_only()) {
      if (stops != m->is_enabled())  // not its own way, which would write that down each time
        stops ? m->StreamingModel::enable() : m->StreamingModel::disable();
    } else if (m->is_enabled()) {
      on.push_back(m->get_id());
    }
  }
  if (on == this->active_)
    return;
  if (on.empty()) {
    this->words_apply_();
    return;
  }
  std::string one = this->set.str("voice.word"), two;
  if (std::find(on.begin(), on.end(), one) == on.end())
    one = on[0];
  for (auto &w : on) {
    if (w != one)
      two = w;
  }
  this->set.set("voice.word", one.c_str());
  this->set.set("voice.word2", two.c_str());
  this->words_apply_();
}

std::string Igor::learn_(const std::string &id, const std::string &config, const uint8_t *model, size_t size) {
  if (id.empty() || id.size() > 40 || id[0] == '_' || id == "stop" ||
      id.find_first_not_of("abcdefghijklmnopqrstuvwxyz0123456789_") != std::string::npos)
    return "a wake word cannot have that name";
  auto had = std::find_if(this->own_.begin(), this->own_.end(), [&](const Word &w) { return w.id == id; });
  if (had == this->own_.end() && this->mww_->get_model_by_id(id) != nullptr)
    return "it has a wake word of that name already";
  How how;
  if (config.size() > CONFIG || !read_how(config, id, how))
    return "the file that says how to use the model cannot be read";
  if (size > SLOT - HEAD)
    return "this model is too large for this device";
  if (size < 1000 || memcmp(model + 4, "TFL3", 4) != 0)
    return "this is not a model for a wake word, or not one of the right kind";
  const esp_partition_t *p = place();
  if (p == nullptr)
    return "this device has no place for wake words";
  int slot = -1;
  if (had != this->own_.end()) {
    slot = had->slot;
    if (!this->mww_->remove_runtime_model(id))
      return "it is busy: try again";
    this->own_.erase(had);
  }
  for (int i = 0; slot < 0 && i < int(p->size / SLOT); i++) {
    if (std::none_of(this->own_.begin(), this->own_.end(), [i](const Word &w) { return w.slot == i; }))
      slot = i;
  }
  if (slot < 0)
    return "there is no room for another wake word";
  Head h{MAGIC, uint32_t(size), uint32_t(config.size()), {}, {}};
  strncpy(h.id, id.c_str(), sizeof(h.id) - 1);
  std::string sum = sha256_hex({{config.data(), config.size()}, {"", 1}, {model, size}}).substr(0, 16);
  strncpy(h.sum, sum.c_str(), sizeof(h.sum) - 1);
  size_t at = slot * SLOT;
  if (esp_partition_erase_range(p, at, SLOT) != ESP_OK || esp_partition_write(p, at + HEAD, model, size) != ESP_OK ||
      esp_partition_write(p, at + sizeof(h), config.data(), config.size()) != ESP_OK ||
      esp_partition_write(p, at, &h, sizeof(h)) != ESP_OK)
    return "it could not be written";
  this->start_word_(Word{id, "", sum, slot});
  bool there = !this->own_.empty() && this->own_.back().id == id;
  if (!there)
    esp_partition_erase_range(p, at, HEAD);
  this->offer_words_();
  this->words_apply_();
  return there ? "" : "this is not a model for a wake word, or not one of the right kind";
}

std::string Igor::forget_(const std::string &id) {
  auto w = std::find_if(this->own_.begin(), this->own_.end(), [&](const Word &q) { return q.id == id; });
  if (w == this->own_.end())
    return "";
  if (!this->mww_->remove_runtime_model(id))
    return "it is busy: try again";
  esp_partition_erase_range(place(), w->slot * SLOT, HEAD);
  this->own_.erase(w);
  this->offer_words_();
  this->words_apply_();
  return "";
}

}  // namespace esphome::igor
