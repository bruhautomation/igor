import esphome.codegen as cg
from esphome.components import update
import esphome.config_validation as cv
from esphome.const import DEVICE_CLASS_FIRMWARE, ENTITY_CATEGORY_CONFIG

from . import CONF_IGOR_ID, Igor, igor_ns

Renewal = igor_ns.class_("Renewal", update.UpdateEntity)

CONFIG_SCHEMA = update.update_schema(
    Renewal, device_class=DEVICE_CLASS_FIRMWARE, entity_category=ENTITY_CATEGORY_CONFIG
).extend({cv.GenerateID(CONF_IGOR_ID): cv.use_id(Igor)})


async def to_code(config):
    var = await update.new_update(config)
    igor = await cg.get_variable(config[CONF_IGOR_ID])
    cg.add(var.set_parent(igor))
    cg.add(igor.set_update(var))
