#pragma once
// The settings that Home Assistant gets too, each as an entity that says what the setting is and sets it.

#include "esphome/components/number/number.h"
#include "esphome/components/select/select.h"
#include "esphome/components/switch/switch.h"
#include "esphome/core/component.h"

#include "igor.h"

#include <cmath>
#include <string>
#include <vector>

namespace esphome::igor {

class Follows : public Component {
 public:
  void set_setting(Igor *p, const char *key) {
    this->parent_ = p;
    this->key_ = key;
  }
  /// After Igor itself, which reads the settings: a higher number starts earlier.
  float get_setup_priority() const override { return setup_priority::LATE - 1.0f; }
  void setup() override {
    this->show_();
    this->parent_->set.watch([this](const std::string &k) {
      if (k == this->key_)
        this->show_();
    });
  }

 protected:
  virtual void show_() = 0;
  Igor *parent_{nullptr};
  std::string key_;
};

class SettingSwitch final : public switch_::Switch, public Follows {
 protected:
  void write_state(bool on) override {
    this->parent_->set.set(this->key_.c_str(), on);
    this->show_();
  }
  void show_() override { this->publish_state(this->parent_->set.is(this->key_.c_str())); }
};

class SettingNumber final : public number::Number, public Follows {
 protected:
  void control(float v) override {
    this->parent_->set.set(this->key_.c_str(), double(v));
    this->show_();
  }
  void show_() override { this->publish_state(float(this->parent_->set.num(this->key_.c_str()))); }
};

class SettingSelect final : public select::Select, public Follows {
 public:
  void set_values(std::vector<std::string> v) { this->values_ = std::move(v); }

 protected:
  void control(size_t i) override {
    if (i < this->values_.size() && !this->values_[i].empty())
      this->parent_->set.set(this->key_.c_str(), this->values_[i].c_str());
    this->show_();
  }
  void show_() override {
    std::string is = this->parent_->set.str(this->key_.c_str());
    size_t at = this->values_.size() - 1;  // a color of its own is the last, "Custom"
    for (size_t i = 0; i < this->values_.size(); i++) {
      if (this->values_[i] == is)
        at = i;
    }
    this->publish_state(at);
  }
  std::vector<std::string> values_;
};

}  // namespace esphome::igor
