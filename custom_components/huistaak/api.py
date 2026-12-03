"""Async client for the Huistaak REST API."""

from __future__ import annotations

import asyncio
from typing import Any

import aiohttp
from homeassistant.exceptions import HomeAssistantError

from .const import API_PREFIX


class HuistaakApiError(HomeAssistantError):
    """Generic Huistaak API error."""


class HuistaakConnectionError(HuistaakApiError):
    """Cannot reach the Huistaak server."""


class HuistaakAuthError(HuistaakApiError):
    """Invalid or missing API token."""


class HuistaakClient:
    """Small wrapper around the Huistaak REST API."""

    def __init__(
        self,
        session: aiohttp.ClientSession,
        base_url: str,
        token: str | None = None,
    ) -> None:
        self._session = session
        self._base_url = base_url.rstrip("/")
        self._headers = {
            "Content-Type": "application/json",
            "X-Huistaak-Source": "home-assistant",
        }
        if token:
            self._headers["Authorization"] = f"Bearer {token}"

    async def _request(
        self,
        method: str,
        path: str,
        json: dict[str, Any] | None = None,
        member_id: int | None = None,
    ) -> Any:
        url = f"{self._base_url}{API_PREFIX}{path}"
        headers = self._headers
        if member_id is not None:
            headers = {**self._headers, "X-Huistaak-Member": str(member_id)}
        try:
            async with asyncio.timeout(10):
                resp = await self._session.request(
                    method, url, headers=headers, json=json
                )
        except (TimeoutError, aiohttp.ClientError) as err:
            raise HuistaakConnectionError(f"Connection to {url} failed: {err}") from err

        if resp.status == 401:
            raise HuistaakAuthError("Invalid or missing API token")
        if resp.status >= 400:
            text = await resp.text()
            raise HuistaakApiError(f"HTTP {resp.status}: {text}")

        if resp.status == 204 or resp.content_length == 0:
            return None
        try:
            return await resp.json(content_type=None)
        except (ValueError, aiohttp.ContentTypeError) as err:
            raise HuistaakApiError(f"Invalid JSON response: {err}") from err

    # -- members -------------------------------------------------------------
    async def async_get_members(self) -> list[dict[str, Any]]:
        return await self._request("GET", "/members")

    # -- tasks / instances ----------------------------------------------------
    async def async_get_open_instances(self) -> list[dict[str, Any]]:
        return await self._request("GET", "/instances/open")

    async def async_complete_instance(
        self, instance_id: int, member_id: int | None = None
    ) -> dict[str, Any]:
        return await self._request(
            "POST",
            f"/instances/{instance_id}/complete",
            {"member_id": member_id},
            member_id=member_id,
        )

    async def async_complete_task(
        self, task_id: int, member_id: int | None = None
    ) -> dict[str, Any]:
        """Complete the task's current pending instance."""
        return await self._request(
            "POST",
            f"/tasks/{task_id}/complete",
            {"member_id": member_id},
            member_id=member_id,
        )

    async def async_reopen_instance(
        self, instance_id: int, member_id: int | None = None
    ) -> dict[str, Any]:
        return await self._request(
            "POST", f"/instances/{instance_id}/reopen", member_id=member_id
        )

    async def async_create_task(
        self, title: str, member_id: int | None = None
    ) -> dict[str, Any]:
        return await self._request(
            "POST",
            "/tasks",
            {"title": title, "type": "single"},
            member_id=member_id,
        )

    # -- shopping ---------------------------------------------------------------
    async def async_get_shopping(self) -> list[dict[str, Any]]:
        return await self._request("GET", "/shopping?include_checked=true")

    async def async_create_shopping(
        self,
        name: str,
        quantity: str = "",
        category: str = "",
        store: str = "",
        created_by: int | None = None,
    ) -> dict[str, Any]:
        return await self._request(
            "POST",
            "/shopping",
            {
                "name": name,
                "quantity": quantity,
                "category": category,
                "store": store,
                "created_by": created_by,
            },
            member_id=created_by,
        )

    async def async_rename_shopping(
        self, item_id: int, name: str, member_id: int | None = None
    ) -> dict[str, Any]:
        return await self._request(
            "PATCH", f"/shopping/{item_id}", {"name": name}, member_id=member_id
        )

    async def async_check_shopping(
        self, item_id: int, checked: bool, member_id: int | None = None
    ) -> dict[str, Any]:
        return await self._request(
            "POST",
            f"/shopping/{item_id}/check",
            {"checked": checked, "member_id": member_id},
            member_id=member_id,
        )

    async def async_delete_shopping(
        self, item_id: int, member_id: int | None = None
    ) -> None:
        await self._request(
            "DELETE", f"/shopping/{item_id}", member_id=member_id
        )

    # -- analytics ---------------------------------------------------------------
    async def async_get_summary(self) -> dict[str, Any]:
        return await self._request("GET", "/analytics/summary")

    # -- combined fetch used by the coordinator ------------------------------------
    async def async_gather_all(self) -> tuple[
        list[dict[str, Any]], list[dict[str, Any]], dict[str, Any]
    ]:
        return await asyncio.gather(
            self.async_get_open_instances(),
            self.async_get_shopping(),
            self.async_get_summary(),
        )
