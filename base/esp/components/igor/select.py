import esphome.codegen as cg
from esphome.components import select
import esphome.config_validation as cv
from esphome.const import CONF_OPTIONS, ENTITY_CATEGORY_CONFIG

from . import CONF_IGOR_ID, CONF_KEY, Igor, igor_ns

SettingSelect = igor_ns.class_("SettingSelect", select.Select, cg.Component)

CONFIG_SCHEMA = (
    select.select_schema(SettingSelect, entity_category=ENTITY_CATEGORY_CONFIG)
    .extend(
        {
            cv.GenerateID(CONF_IGOR_ID): cv.use_id(Igor),
            cv.Required(CONF_KEY): cv.string_strict,
            cv.Required(CONF_OPTIONS): cv.ensure_list(cv.string_strict),
            cv.Required("values"): cv.ensure_list(cv.string),
        }
    )
    .extend(cv.COMPONENT_SCHEMA)
)


async def to_code(config):
    var = await select.new_select(config, options=config[CONF_OPTIONS])
    await cg.register_component(var, config)
    cg.add(var.set_setting(await cg.get_variable(config[CONF_IGOR_ID]), config[CONF_KEY]))
    cg.add(var.set_values(config["values"]))
