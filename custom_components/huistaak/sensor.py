"""Sensor platform for Huistaak."""

from __future__ import annotations

from homeassistant.components.sensor import SensorEntity
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import DOMAIN
from .coordinator import HuistaakCoordinator

# (key used for unique_id, entity_id and translation, field in /analytics/summary, icon)
SENSORS = [
    ("overdue_tasks", "overdue_now", "mdi:alert-circle"),
    ("pending_open", "pending_open", "mdi:checkbox-marked-circle-outline"),
    ("completed_last_7d", "completed_last_7d", "mdi:check-all"),
    ("shopping_unchecked", "shopping_unchecked", "mdi:cart-outline"),
]


async def async_setup_entry(
    hass: HomeAssistant, entry: ConfigEntry, async_add_entities: AddEntitiesCallback
) -> None:
    runtime = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(
        HuistaakSensor(entry, runtime, key, field, icon) for key, field, icon in SENSORS
    )


class HuistaakSensor(CoordinatorEntity[HuistaakCoordinator], SensorEntity):
    """Summary sensor backed by the Huistaak analytics endpoint."""

    _attr_has_entity_name = True
    _attr_native_unit_of_measurement = "count"

    def __init__(
        self, entry: ConfigEntry, runtime, key: str, field: str, icon: str
    ) -> None:
        super().__init__(runtime.coordinator)
        self._field = field
        # Only used for new registry entries; existing installs keep their IDs.
        self.entity_id = f"sensor.huistaak_{key}"
        self._attr_unique_id = f"{entry.entry_id}-{key}"
        self._attr_translation_key = key
        self._attr_icon = icon
        self._attr_device_info = runtime.coordinator.device_info

    @property
    def native_value(self) -> int:
        return int(self.coordinator.data["summary"].get(self._field, 0))
