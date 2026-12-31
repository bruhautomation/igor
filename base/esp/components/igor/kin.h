#pragma once
// The other devices of the house, as internal/kin speaks to them: which of those that heard the wake word
// answers, and the intercom. Everything here runs in the main loop.

#include <array>
#include <atomic>
#include <cstdint>
#include <deque>
#include <functional>
#include <map>
#include <mutex>
#include <string>
#include <vector>

#include <lwip/sockets.h>
#include <psa/crypto.h>

namespace esphome::igor {

struct Peer {
  std::string id, name, room, address;
  bool mic{false}, speaker{false};
  sockaddr_in at{};
};

enum class Call : uint8_t { OFF, CALLING, RINGING, TALKING, TELLING, HEARING };
enum class Answer : uint8_t { ASK, AT_ONCE, NEVER };

class Kin {
 public:
  static constexpr uint16_t PORT = 6054;
  static constexpr size_t FRAME = 320;  // samples of 16 kHz sound in a message

  std::string id;                             // this device's name on the network
  std::function<void()> changed;              // who there is
  std::function<void()> called;               // the intercom's state
  std::function<Answer(bool all)> what_to_do;  // with a call that comes
  std::function<bool()> deaf;                 // the microphone is off
  std::function<void(bool)> decided;          // whether this one answers, after claim()

  /// Takes what the panel says, as JSON; empty when it was fine.
  std::string told(const std::string &json);
  void load();
  void loop();

  const std::vector<Peer> &peers() const { return this->peers_; }
  const Peer *find(const std::string &who) const;

  /// Asks who heard it best. False when there is nobody to ask.
  bool claim(double score);

  Call state() const { return this->is_; }
  const Peer &with() const { return this->with_; }
  bool other_deaf() const { return this->other_deaf_; }
  const std::string &note() const { return this->note_; }
  void start(const Peer &p);
  void everyone();
  void accept();
  void end() { this->end_(""); }
  /// What the microphone hears, 20 ms of it. From any task.
  void say(const int16_t *s);
  bool speaks() const { return this->speaks_; }
  /// The next 20 ms of the other's voice; false when there is none yet.
  bool next(int16_t *out);

 protected:
  bool take_(const std::string &json);
  void open_();
  void send_(const Peer &p, uint8_t what, const uint8_t *body, size_t n);
  void sign_(const Peer &p, uint8_t what, int more = -1);
  void read_(const uint8_t *b, size_t n, const sockaddr_in &from);
  void hear_(const Peer &p, uint8_t what, const uint8_t *b, size_t n);
  void set_(Call c, const Peer &p, const std::string &note = "");
  void invite_();
  void end_(const std::string &note);

  int fd_{-1};
  psa_key_id_t key_{0};
  std::string kept_;
  std::vector<Peer> peers_;
  uint64_t last_{0};

  struct Heard {
    uint64_t top{0};
    std::array<uint64_t, 64> past{};
    size_t n{0};
    bool fresh(uint64_t v);
  };
  struct Bid {
    double score{0};
    bool taken{false};
    uint32_t at{0};
  };
  std::map<std::string, Heard> seen_;
  std::map<std::string, Bid> claims_;
  int claiming_{0};
  double score_{0};
  uint32_t claimed_{0};

  Call is_{Call::OFF};
  Peer with_;
  std::string note_;
  bool other_deaf_{false};
  uint32_t call_{0}, past_{0}, since_{0}, sign_at_{0}, asked_{0};
  std::vector<Peer> to_;
  std::deque<std::array<int16_t, FRAME>> in_;
  bool flows_{false};

  std::atomic<bool> speaks_{false};
  std::mutex said_lock_;
  std::deque<std::array<int16_t, FRAME>> said_;
};

}  // namespace esphome::igor
