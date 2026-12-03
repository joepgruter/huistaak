"""Config flow for the Huistaak integration."""

from __future__ import annotations

import logging
from typing import Any

import aiohttp
import voluptuous as vol
from homeassistant import config_entries
from homeassistant.const import CONF_TOKEN, CONF_URL
from homeassistant.core import callback
from homeassistant.helpers.aiohttp_client import async_get_clientsession
from homeassistant.helpers.selector import (
    SelectOptionDict,
    SelectSelector,
    SelectSelectorConfig,
)

from . import resolve_default_member
from .api import HuistaakApiError, HuistaakAuthError, HuistaakClient
from .const import CONF_DEFAULT_MEMBER, DOMAIN, USER_MEMBER_MAP

_LOGGER = logging.getLogger(__name__)


STEP_USER_SCHEMA = vol.Schema(
    {
        vol.Required(CONF_URL): str,
        vol.Optional(CONF_TOKEN, default=""): str,
    }
)


class HuistaakConfigFlow(config_entries.ConfigFlow, domain=DOMAIN):
    """Handle the Huistaak config flow."""

    VERSION = 1

    async def async_step_user(self, user_input: dict[str, Any] | None = None):
        errors: dict[str, str] = {}
        if user_input is not None:
            session = async_get_clientsession(self.hass)
            client = HuistaakClient(
                session, user_input[CONF_URL], user_input.get(CONF_TOKEN) or None
            )
            try:
                await client.async_get_members()
            except HuistaakAuthError:
                errors["base"] = "invalid_auth"
            except (HuistaakApiError, aiohttp.ClientError):
                errors["base"] = "cannot_connect"
            else:
                self._async_abort_entries_match(
                    {
                        CONF_URL: user_input[CONF_URL],
                        CONF_TOKEN: user_input.get(CONF_TOKEN),
                    }
                )
                return self.async_create_entry(title="Huistaak", data=user_input)

        return self.async_show_form(
            step_id="user", data_schema=STEP_USER_SCHEMA, errors=errors
        )

    @staticmethod
    @callback
    def async_get_options_flow(
        config_entry: config_entries.ConfigEntry,
    ) -> HuistaakOptionsFlow:
        """Create the options flow."""
        return HuistaakOptionsFlow()


def _user_key(name: str, user_id: str) -> str:
    """Form key that doubles as a readable label: 'Name (user-id)'."""
    return f"{name} ({user_id})"


class HuistaakOptionsFlow(config_entries.OptionsFlow):
    """Options flow: link Home Assistant users to Huistaak members."""

    async def async_step_init(self, user_input: dict[str, Any] | None = None):
        entry = self.config_entry
        hass = self.hass
        runtime = hass.data.get(DOMAIN, {}).get(entry.entry_id)
        if runtime is not None:
            client = runtime.client
        else:
            client = HuistaakClient(
                async_get_clientsession(hass),
                entry.data[CONF_URL],
                entry.data.get(CONF_TOKEN) or None,
            )
        try:
            members = await client.async_get_members()
        except (HuistaakApiError, aiohttp.ClientError) as err:
            _LOGGER.error("Options flow could not reach Huistaak: %s", err)
            return self.async_abort(reason="cannot_connect")

        users = [
            u
            for u in hass.auth.users
            if u.is_active and not u.system_generated and u.name
        ]
        current_map: dict[str, Any] = entry.options.get(USER_MEMBER_MAP, {})
        valid_member_ids = {str(m["id"]) for m in members}

        if user_input is not None:
            mapping: dict[str, int] = {}
            for user in users:
                value = user_input.get(_user_key(user.name, user.id))
                if value:
                    mapping[user.id] = int(value)
            return self.async_create_entry(
                title="",
                data={
                    USER_MEMBER_MAP: mapping,
                    # Member id as a string, or "" for none.
                    CONF_DEFAULT_MEMBER: user_input.get(CONF_DEFAULT_MEMBER) or "",
                },
            )

        member_options = [
            SelectOptionDict(value=str(m["id"]), label=m["name"]) for m in members
        ]
        member_select = SelectSelector(
            SelectSelectorConfig(options=member_options, include_none=True)
        )

        schema: dict[Any, Any] = {}
        for user in users:
            key = _user_key(user.name, user.id)
            current: Any = None
            for uid, mid in current_map.items():
                if uid == user.id and str(mid) in valid_member_ids:
                    current = str(mid)
            schema[vol.Optional(key, default=current)] = member_select
        default_member_id = resolve_default_member(
            entry.options.get(CONF_DEFAULT_MEMBER, entry.data.get(CONF_DEFAULT_MEMBER)),
            members,
        )
        schema[
            vol.Optional(
                CONF_DEFAULT_MEMBER,
                default=None if default_member_id is None else str(default_member_id),
            )
        ] = member_select

        return self.async_show_form(step_id="init", data_schema=vol.Schema(schema))
