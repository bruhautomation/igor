import esphome.codegen as cg
from esphome.components import light
import esphome.config_validation as cv
from esphome.const import CONF_ID, CONF_OUTPUT_ID

from . import CONF_IGOR_ID, Igor, igor_ns

RingLight = igor_ns.class_("RingLight", light.LightOutput)
Option = igor_ns.struct("Option")

CONFIG_SCHEMA = light.RGB_LIGHT_SCHEMA.extend(
    {
        cv.GenerateID(CONF_OUTPUT_ID): cv.declare_id(RingLight),
        cv.GenerateID(CONF_IGOR_ID): cv.use_id(Igor),
        cv.Required("looks"): {cv.string_strict: cv.string_strict},
    }
)


async def to_code(config):
    var = await light.new_light(config)
    igor = await cg.get_variable(config[CONF_IGOR_ID])
    cg.add(var.set_parent(igor))
    cg.add(
        var.set_looks(
            [cg.StructInitializer(Option, ("value", v), ("name", k)) for k, v in config["looks"].items()]
        )
    )
    cg.add(igor.set_ring(await cg.get_variable(config[CONF_ID]), var))
