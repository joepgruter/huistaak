"""Sensor platform for Huistaak."""

from __future__ import annotations

import logging
from typing import Any

from homeassistant.components.sensor import SensorEntity
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import DOMAIN
from .coordinator import HuistaakCoordinator

_LOGGER = logging.getLogger(__name__)

SENSORS = [
    ("overdue_tasks", "Overdue tasks", "mdi:alert-circle", "count"),
    ("pending_open", "Open tasks", "mdi:checkbox-marked-circle-outline", "count"),
    ("completed_last_7d", "Completed last 7 days", "mdi:check-all", "count"),
    ("shopping_unchecked", "Shopping to buy", "mdi:cart-outline", "count"),
]


async def async_setup_entry(
    hass: HomeAssistant, entry: ConfigEntry, async_add_entities: AddEntitiesCallback
) -> None:
    runtime = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(
        HuistaakSensor(entry, runtime, key, name, icon, unit)
        for key, name, icon, unit in SENSORS
    )


class HuistaakSensor(CoordinatorEntity[HuistaakCoordinator], SensorEntity):
    """Summary sensor backed by the Huistaak analytics endpoint."""

    _attr_has_entity_name = True

    def __init__(
        self,
        entry: ConfigEntry,
        runtime,
        key: str,
        name: str,
        icon: str,
        unit: str,
    ) -> None:
        super().__init__(runtime.coordinator)
        self._key = key
        self._attr_unique_id = f"{entry.entry_id}-{key}"
        self._attr_name = name
        self._attr_icon = icon
        self._attr_native_unit_of_measurement = unit

    @property
    def native_value(self) -> int:
        summary: dict[str, Any] = self.coordinator.data.get("summary", {})
        return int(summary.get(self._key, 0))
