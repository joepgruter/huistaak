"""Data update coordinator for the Huistaak integration."""

from __future__ import annotations

import logging
from typing import Any, TypedDict

from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.update_coordinator import DataUpdateCoordinator

from .api import HuistaakClient
from .const import DEFAULT_UPDATE_INTERVAL, DOMAIN

_LOGGER = logging.getLogger(__name__)


class HuistaakData(TypedDict):
    instances: list[dict[str, Any]]
    shopping: list[dict[str, Any]]
    members: list[dict[str, Any]]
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

    async def _async_update_data(self) -> HuistaakData:
        instances, shopping, members, summary = await self.client.async_gather_all()
        return {
            "instances": instances,
            "shopping": shopping,
            "members": members,
            "summary": summary,
        }
