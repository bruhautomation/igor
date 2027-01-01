"""Igor on a microcontroller: what makes a voice device the same as every other one of the house's."""

import esphome.codegen as cg
from esphome.components import (
    api,
    binary_sensor,
    event,
    light,
    media_player,
    micro_wake_word,
    microphone,
    sensor,
    socket,
    speaker,
    text_sensor,
    time,
    voice_assistant,
)
from esphome.components.esp32 import (
    add_idf_sdkconfig_option,
    add_partition,
    include_builtin_idf_component,
)
import esphome.config_validation as cv
from esphome.const import CONF_ID, CONF_MODEL, CONF_VERSION
from esphome.core import CORE

CODEOWNERS = ["@bruhautomation"]
DEPENDENCIES = ["api", "esp32", "network", "wifi", "light", "sendspin", "update"]
AUTO_LOAD = ["json"]

igor_ns = cg.esphome_ns.namespace("igor")
Igor = igor_ns.class_("Igor", cg.Component)
Meter = igor_ns.class_("Meter", speaker.Speaker, cg.Component)

CONF_IGOR_ID = "igor_id"
CONF_KEY = "key"

SourceSpeaker = cg.esphome_ns.namespace("mixer_speaker").class_("SourceSpeaker")
SendspinHub = cg.esphome_ns.namespace("sendspin_").class_("SendspinHub")

TEXTS = ["ip", "code", "last_heard", "last_reply", "next_timer", "intercom"]
NUMBERS = ["timers", "heat"]

# What it is given, by the function that takes it.
PARTS = {
    "microphone": microphone.Microphone,
    "wake_words": micro_wake_word.MicroWakeWord,
    "assistant": voice_assistant.VoiceAssistant,
    "player": media_player.MediaPlayer,
    "music": SourceSpeaker,
    "sounds": speaker.Speaker,
    "meter": Meter,
    "sync": SendspinHub,
    "clock": time.RealTimeClock,
    "slide": binary_sensor.BinarySensor,
    "event": event.Event,
    "strip": light.LightState,
}

CONFIG_SCHEMA = cv.All(
    cv.Schema(
        {
            cv.GenerateID(): cv.declare_id(Igor),
            cv.Required("device"): cv.string_strict,
            cv.Required(CONF_MODEL): cv.string_strict,
            cv.Required(CONF_VERSION): cv.version_number,
            cv.Required("settings"): cv.file_,
            cv.Required("page"): cv.file_,
            cv.Required("tunes"): cv.file_,
            cv.Optional("front", default=0): cv.positive_int,
            cv.Optional("words_size", default=0x200000): cv.positive_int,
            cv.Required("texts"): {cv.Required(k): cv.use_id(text_sensor.TextSensor) for k in TEXTS},
            cv.Required("numbers"): {cv.Required(k): cv.use_id(sensor.Sensor) for k in NUMBERS},
            **{
                (cv.Optional if k in ("slide", "sync", "event", "strip") else cv.Required)(k): cv.use_id(v)
                for k, v in PARTS.items()
            },
        }
    ).extend(cv.COMPONENT_SCHEMA),
    socket.consume_sockets(8, "igor"),  # the page's five, and some for when others take more than they said
    socket.consume_sockets(1, "igor", socket.SocketType.TCP_LISTEN),
    socket.consume_sockets(3, "igor", socket.SocketType.UDP),  # the page's two, and the intercom
)


def _file(var, config, key, set_):
    from esphome.core import HexInt

    data = CORE.relative_config_path(config[key]).read_bytes()
    array = cg.RawExpression(f"igor_{key}")
    cg.add_global(
        cg.RawStatement(
            f"static const uint8_t igor_{key}[] = {{{','.join(str(HexInt(b)) for b in data)}}};"
        )
    )
    cg.add(set_(array, len(data)))


async def to_code(config):
    var = cg.new_Pvariable(config[CONF_ID])
    await cg.register_component(var, config)
    version = str(config[CONF_VERSION])
    cg.add(var.set_device(config["device"], config[CONF_MODEL], version))
    cg.add_define("IGOR_DEVICE", config["device"])
    cg.add_define("IGOR_VERSION", version)
    cg.add(var.set_front(config["front"]))
    _file(var, config, "settings", var.set_settings)
    _file(var, config, "page", var.set_page)
    _file(var, config, "tunes", var.set_tunes)
    for key in PARTS:
        if key in config:
            cg.add(getattr(var, f"set_{key}")(await cg.get_variable(config[key])))
    for key in TEXTS:
        cg.add(var.set_text(key, await cg.get_variable(config["texts"][key])))
    for key in NUMBERS:
        cg.add(var.set_number(key, await cg.get_variable(config["numbers"][key])))
    include_builtin_idf_component("esp_http_server")
    add_idf_sdkconfig_option("CONFIG_HTTPD_MAX_REQ_HDR_LEN", 2048)
    add_partition("words", "data", 0x40, config["words_size"])
