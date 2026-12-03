"""Todo list platform for Huistaak: tasks and shopping list."""

from __future__ import annotations

import logging
from datetime import datetime, timezone
from typing import Any

from homeassistant.components.todo import (
    TodoItem,
    TodoItemStatus,
    TodoListEntity,
    TodoListEntityFeature,
)
from homeassistant.config_entries import ConfigEntry
from homeassistant.core import HomeAssistant
from homeassistant.helpers.entity_platform import AddEntitiesCallback
from homeassistant.helpers.update_coordinator import CoordinatorEntity

from .const import DOMAIN
from .coordinator import HuistaakCoordinator

_LOGGER = logging.getLogger(__name__)


def _parse_due(raw: str) -> datetime:
    return datetime.fromisoformat(raw.replace("Z", "+00:00")).astimezone(timezone.utc)


async def async_setup_entry(
    hass: HomeAssistant, entry: ConfigEntry, async_add_entities: AddEntitiesCallback
) -> None:
    runtime = hass.data[DOMAIN][entry.entry_id]
    async_add_entities(
        [HuistaakTasksTodo(entry, runtime), HuistaakShoppingTodo(entry, runtime)]
    )


class _HuistaakTodoBase(CoordinatorEntity[HuistaakCoordinator], TodoListEntity):
    """Shared behavior for Huistaak todo entities."""

    _attr_has_entity_name = True

    def __init__(self, entry: ConfigEntry, runtime) -> None:
        super().__init__(runtime.coordinator)
        self._entry = entry
        self._runtime = runtime
        self._attr_unique_id = f"{entry.entry_id}-{self.entity_kind}"

    @property
    def entity_kind(self) -> str:  # pragma: no cover - overridden
        return "base"

    @property
    def _member_id(self) -> int | None:
        """Huistaak member for the acting Home Assistant user (if any).

        Entity service calls (todo items are updated via the todo.* services)
        run with self._context set to the service call context, which carries
        the user_id of whoever triggered the action. Falls back to the
        configured default member.
        """
        return self._runtime.member_id_for_context(getattr(self, "_context", None))

    async def _async_write(self, coro) -> None:
        """Push a change to the API and refresh coordinator data."""
        await coro
        await self.coordinator.async_request_refresh()


class HuistaakTasksTodo(_HuistaakTodoBase):
    """Open household tasks as a to-do list."""

    _attr_name = "Tasks"
    _attr_supported_features = (
        TodoListEntityFeature.CREATE_TODO_ITEM | TodoListEntityFeature.UPDATE_TODO_ITEM
    )

    @property
    def entity_kind(self) -> str:
        return "tasks"

    @property
    def icon(self) -> str:
        return "mdi:checkbox-marked-circle-outline"

    async def async_get_todo_items(self) -> list[TodoItem]:
        items: list[TodoItem] = []
        for inst in self.coordinator.data.get("instances", []):
            try:
                due = _parse_due(inst["due_at"])
            except (KeyError, ValueError):
                due = None
            items.append(
                TodoItem(
                    uid=str(inst["id"]),
                    summary=inst.get("task_title") or "Task",
                    status=TodoItemStatus.NEEDS_ACTION,
                    due=due,
                    description=(
                        f"due: {inst.get('due_at', '')}"
                    ),
                )
            )
        return items

    async def async_create_todo_item(self, item: TodoItem) -> None:
        await self._async_write(
            self._runtime.client.async_create_task(item.summary, self._member_id)
        )

    async def async_update_todo_item(self, item: TodoItem) -> None:
        uid = int(item.uid)
        if item.status == TodoItemStatus.COMPLETED:
            await self._async_write(
                self._runtime.client.async_complete_instance(uid, self._member_id)
            )
        else:
            await self._async_write(
                self._runtime.client.async_reopen_instance(uid, self._member_id)
            )


class HuistaakShoppingTodo(_HuistaakTodoBase):
    """Shopping list as a to-do list."""

    _attr_name = "Shopping list"
    _attr_supported_features = (
        TodoListEntityFeature.CREATE_TODO_ITEM
        | TodoListEntityFeature.UPDATE_TODO_ITEM
        | TodoListEntityFeature.DELETE_TODO_ITEM
    )

    @property
    def entity_kind(self) -> str:
        return "shopping"

    @property
    def icon(self) -> str:
        return "mdi:cart-outline"

    def _find(self, uid: str) -> dict[str, Any] | None:
        for s in self.coordinator.data.get("shopping", []):
            if str(s["id"]) == uid:
                return s
        return None

    async def async_get_todo_items(self) -> list[TodoItem]:
        items: list[TodoItem] = []
        for s in self.coordinator.data.get("shopping", []):
            summary = s.get("name") or "Item"
            if s.get("quantity"):
                summary = f"{summary} ({s['quantity']})"
            description_parts = [
                p
                for p in (s.get("category", ""), s.get("store", ""))
                if p
            ]
            items.append(
                TodoItem(
                    uid=str(s["id"]),
                    summary=summary,
                    status=(
                        TodoItemStatus.COMPLETED
                        if s.get("checked")
                        else TodoItemStatus.NEEDS_ACTION
                    ),
                    description=" · ".join(description_parts),
                )
            )
        return items

    async def async_create_todo_item(self, item: TodoItem) -> None:
        await self._async_write(
            self._runtime.client.async_create_shopping(
                item.summary, created_by=self._member_id
            )
        )

    async def async_update_todo_item(self, item: TodoItem) -> None:
        current = self._find(item.uid)
        if current is None:
            return
        new_status = item.status
        old_status = (
            TodoItemStatus.COMPLETED
            if current.get("checked")
            else TodoItemStatus.NEEDS_ACTION
        )
        if new_status != old_status:
            await self._async_write(
                self._runtime.client.async_check_shopping(
                    current["id"],
                    new_status == TodoItemStatus.COMPLETED,
                    self._member_id,
                )
            )
        elif item.summary and item.summary != current.get("name"):
            await self._async_write(
                self._runtime.client.async_update_shopping(
                    current["id"], name=item.summary, member_id=self._member_id
                )
            )

    async def async_delete_todo_items(self, uids: list[str]) -> None:
        for uid in uids:
            await self._runtime.client.async_delete_shopping(
                int(uid), self._member_id
            )
        await self.coordinator.async_request_refresh()
