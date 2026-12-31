import esphome.codegen as cg
from esphome.components import number
import esphome.config_validation as cv
from esphome.const import CONF_MAX_VALUE, CONF_MIN_VALUE, CONF_STEP, ENTITY_CATEGORY_CONFIG

from . import CONF_IGOR_ID, CONF_KEY, Igor, igor_ns

SettingNumber = igor_ns.class_("SettingNumber", number.Number, cg.Component)

CONFIG_SCHEMA = (
    number.number_schema(SettingNumber, entity_category=ENTITY_CATEGORY_CONFIG)
    .extend(
        {
            cv.GenerateID(CONF_IGOR_ID): cv.use_id(Igor),
            cv.Required(CONF_KEY): cv.string_strict,
            cv.Required(CONF_MIN_VALUE): cv.float_,
            cv.Required(CONF_MAX_VALUE): cv.float_,
            cv.Required(CONF_STEP): cv.positive_float,
        }
    )
    .extend(cv.COMPONENT_SCHEMA)
)


async def to_code(config):
    var = await number.new_number(
        config, min_value=config[CONF_MIN_VALUE], max_value=config[CONF_MAX_VALUE], step=config[CONF_STEP]
    )
    await cg.register_component(var, config)
    cg.add(var.set_setting(await cg.get_variable(config[CONF_IGOR_ID]), config[CONF_KEY]))
