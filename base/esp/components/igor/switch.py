import esphome.codegen as cg
from esphome.components import switch
import esphome.config_validation as cv
from esphome.const import ENTITY_CATEGORY_CONFIG

from . import CONF_IGOR_ID, CONF_KEY, Igor, igor_ns

SettingSwitch = igor_ns.class_("SettingSwitch", switch.Switch, cg.Component)

CONFIG_SCHEMA = (
    switch.switch_schema(SettingSwitch, entity_category=ENTITY_CATEGORY_CONFIG, default_restore_mode="DISABLED")
    .extend({cv.GenerateID(CONF_IGOR_ID): cv.use_id(Igor), cv.Required(CONF_KEY): cv.string_strict})
    .extend(cv.COMPONENT_SCHEMA)
)


async def to_code(config):
    var = await switch.new_switch(config)
    await cg.register_component(var, config)
    cg.add(var.set_setting(await cg.get_variable(config[CONF_IGOR_ID]), config[CONF_KEY]))
