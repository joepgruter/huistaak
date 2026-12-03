"""The Huistaak integration."""

from __future__ import annotations

from pathlib import Path

import voluptuous as vol
from homeassistant.components.frontend import add_extra_js_url
from homeassistant.components.http import StaticPathConfig
from homeassistant.config_entries import ConfigEntry
from homeassistant.const import CONF_TOKEN, CONF_URL
from homeassistant.core import HomeAssistant, ServiceCall
from homeassistant.exceptions import (
    ConfigEntryAuthFailed,
    ConfigEntryNotReady,
    ServiceValidationError,
)
from homeassistant.helpers import config_validation as cv
from homeassistant.helpers.aiohttp_client import async_get_clientsession
from homeassistant.helpers.typing import ConfigType

from .api import HuistaakAuthError, HuistaakClient, HuistaakApiError
from .const import CONF_DEFAULT_MEMBER, DOMAIN, PLATFORMS, USER_MEMBER_MAP
from .coordinator import HuistaakCoordinator

CONFIG_SCHEMA = cv.config_entry_only_config_schema(DOMAIN)

CARD_FILE = Path(__file__).parent / "frontend" / "huistaak-card.js"
CARD_URL = "/huistaak/huistaak-card.js"

SERVICE_COMPLETE_TASK = "complete_task"
SERVICE_ADD_SHOPPING_ITEM = "add_shopping_item"

SCHEMA_COMPLETE_TASK = vol.Schema(
    {
        vol.Required("task_id"): vol.Coerce(int),
        vol.Optional("member_id"): vol.Coerce(int),
    }
)

SCHEMA_ADD_SHOPPING_ITEM = vol.Schema(
    {
        vol.Required("name"): str,
        vol.Optional("quantity", default=""): str,
        vol.Optional("category", default=""): str,
        vol.Optional("store", default=""): str,
    }
)


class HuistaakRuntimeData:
    """Runtime data attached to the config entry."""

    def __init__(
        self,
        client: HuistaakClient,
        coordinator: HuistaakCoordinator,
        default_member_id: int | None,
        user_member_map: dict[str, int],
    ) -> None:
        self.client = client
        self.coordinator = coordinator
        self.default_member_id = default_member_id
        # Maps Home Assistant user IDs to Huistaak member IDs.
        self.user_member_map = user_member_map

    def member_id_for_context(self, context) -> int | None:
        """Resolve the Huistaak member for an acting Home Assistant user.

        Falls back to the configured default member when the user has no
        mapping (or the call has no user context, e.g. an automation).
        """
        user_id = getattr(context, "user_id", None) if context is not None else None
        if user_id and user_id in self.user_member_map:
            return self.user_member_map[user_id]
        return self.default_member_id


def resolve_default_member(raw, members: list[dict]) -> int | None:
    """Default member as stored: a member id, or a name from versions before 1.2."""
    for m in members:
        if str(m["id"]) == str(raw) or (raw and m["name"] == raw):
            return m["id"]
    return None


def _runtime(hass: HomeAssistant) -> HuistaakRuntimeData:
    # shortcut: uses the first loaded server, add a config-entry field if one HA needs several.
    runtimes = list(hass.data.get(DOMAIN, {}).values())
    if not runtimes:
        raise ServiceValidationError("Huistaak is niet geladen.")
    return runtimes[0]


async def async_setup(hass: HomeAssistant, config: ConfigType) -> bool:
    """Serve the Huistaak Lovelace card and register the actions."""
    await hass.http.async_register_static_paths(
        [StaticPathConfig(CARD_URL, str(CARD_FILE), False)]
    )
    # File mtime busts the browser cache whenever HACS ships a new card.
    mtime = (await hass.async_add_executor_job(CARD_FILE.stat)).st_mtime
    add_extra_js_url(hass, f"{CARD_URL}?v={int(mtime)}")

    async def async_complete_task(call: ServiceCall) -> None:
        """Complete a task's current pending instance, attributing it to a member."""
        runtime = _runtime(hass)
        member_id = call.data.get("member_id") or runtime.member_id_for_context(
            call.context
        )
        await runtime.client.async_complete_task(call.data["task_id"], member_id)
        await runtime.coordinator.async_request_refresh()

    async def async_add_shopping_item(call: ServiceCall) -> None:
        """Add an item to the shopping list."""
        runtime = _runtime(hass)
        await runtime.client.async_create_shopping(
            call.data["name"],
            call.data["quantity"],
            call.data["category"],
            call.data["store"],
            created_by=runtime.member_id_for_context(call.context),
        )
        await runtime.coordinator.async_request_refresh()

    hass.services.async_register(
        DOMAIN, SERVICE_COMPLETE_TASK, async_complete_task, schema=SCHEMA_COMPLETE_TASK
    )
    hass.services.async_register(
        DOMAIN,
        SERVICE_ADD_SHOPPING_ITEM,
        async_add_shopping_item,
        schema=SCHEMA_ADD_SHOPPING_ITEM,
    )
    return True


async def async_setup_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    """Set up Huistaak from a config entry."""
    hass.data.setdefault(DOMAIN, {})

    session = async_get_clientsession(hass)
    client = HuistaakClient(
        session, entry.data[CONF_URL], entry.data.get(CONF_TOKEN) or None
    )

    try:
        members = await client.async_get_members()
    except HuistaakAuthError as err:
        raise ConfigEntryAuthFailed from err
    except HuistaakApiError as err:
        raise ConfigEntryNotReady from err

    member_ids = {m["id"] for m in members}
    default_member_id = resolve_default_member(
        entry.options.get(CONF_DEFAULT_MEMBER, entry.data.get(CONF_DEFAULT_MEMBER)),
        members,
    )

    # Home Assistant user -> Huistaak member linking (options flow), filtered
    # against members that still exist.
    user_member_map: dict[str, int] = {}
    for user_id, raw_member_id in entry.options.get(USER_MEMBER_MAP, {}).items():
        try:
            member_id = int(raw_member_id)
        except (TypeError, ValueError):
            continue
        if member_id in member_ids:
            user_member_map[user_id] = member_id

    coordinator = HuistaakCoordinator(hass, client, entry)
    await coordinator.async_config_entry_first_refresh()

    hass.data[DOMAIN][entry.entry_id] = HuistaakRuntimeData(
        client=client,
        coordinator=coordinator,
        default_member_id=default_member_id,
        user_member_map=user_member_map,
    )

    await hass.config_entries.async_forward_entry_setups(entry, PLATFORMS)

    entry.async_on_unload(entry.add_update_listener(async_reload_entry))
    return True


async def async_reload_entry(hass: HomeAssistant, entry: ConfigEntry) -> None:
    """Reload the entry when its options change."""
    await hass.config_entries.async_reload(entry.entry_id)


async def async_unload_entry(hass: HomeAssistant, entry: ConfigEntry) -> bool:
    """Unload a config entry."""
    unloaded = await hass.config_entries.async_unload_platforms(entry, PLATFORMS)
    if unloaded:
        hass.data[DOMAIN].pop(entry.entry_id)
    return unloaded
