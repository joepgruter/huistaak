"""Data update coordinator for the Huistaak integration."""

from __future__ import annotations

import logging
from typing import Any, TypedDict

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.device_registry import DeviceInfo
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator, UpdateFailed

from .api import HuistaakApiError, HuistaakClient
from .const import DEFAULT_UPDATE_INTERVAL, DOMAIN

_LOGGER = logging.getLogger(__name__)


class HuistaakData(TypedDict):
    instances: list[dict[str, Any]]
    shopping: list[dict[str, Any]]
    summary: dict[str, Any]


class HuistaakCoordinator(DataUpdateCoordinator[HuistaakData]):
    """Polls the Huistaak API for tasks, shopping and analytics summary."""

    def __init__(
        self, hass: HomeAssistant, client: HuistaakClient, entry: ConfigEntry
    ) -> None:
        super().__init__(
            hass,
            _LOGGER,
            name=DOMAIN,
            update_interval=DEFAULT_UPDATE_INTERVAL,
            config_entry=entry,
        )
        self.client = client
        # One device per server, so all entities are grouped under "Huistaak".
        self.device_info = DeviceInfo(
            identifiers={(DOMAIN, entry.entry_id)}, name="Huistaak"
        )

    async def _async_update_data(self) -> HuistaakData:
        try:
            instances, shopping, summary = await self.client.async_gather_all()
        except HuistaakApiError as err:
            raise UpdateFailed(str(err)) from err
        return {"instances": instances, "shopping": shopping, "summary": summary}
