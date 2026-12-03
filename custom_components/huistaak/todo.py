"""Todo list platform for Huistaak: tasks and shopping list."""

from __future__ import annotations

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


def _parse_due(raw: str) -> datetime:
    return datetime.fromisoformat(raw.replace("Z", "+00:00")).astimezone(timezone.utc)


def _shopping_summary(s: dict[str, Any]) -> str:
    """Text Home Assistant shows for a shopping item: 'name (quantity)'."""
    summary = s.get("name") or "Item"
    return f"{summary} ({s['quantity']})" if s.get("quantity") else summary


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
    _kind: str  # unique_id suffix, set by subclasses
    _object_id: str  # entity_id for new installs, set by subclasses

    def __init__(self, entry: ConfigEntry, runtime) -> None:
        super().__init__(runtime.coordinator)
        self._runtime = runtime
        # Only used for new registry entries; existing installs keep their IDs.
        self.entity_id = f"todo.{self._object_id}"
        self._attr_unique_id = f"{entry.entry_id}-{self._kind}"
        self._attr_device_info = runtime.coordinator.device_info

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

    _kind = "tasks"
    _object_id = "huistaak_tasks"
    _attr_translation_key = "tasks"
    _attr_icon = "mdi:checkbox-marked-circle-outline"
    _attr_supported_features = (
        TodoListEntityFeature.CREATE_TODO_ITEM | TodoListEntityFeature.UPDATE_TODO_ITEM
    )

    @property
    def todo_items(self) -> list[TodoItem]:
        items: list[TodoItem] = []
        for inst in self.coordinator.data["instances"]:
            try:
                due = _parse_due(inst["due_at"])
            except (KeyError, ValueError):
                due = None
            items.append(
                TodoItem(
                    uid=str(inst["id"]),
                    summary=inst.get("task_title") or "Taak",
                    status=TodoItemStatus.NEEDS_ACTION,
                    due=due,
                    description=(inst.get("assignee") or {}).get("name", ""),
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

    _kind = "shopping"
    _object_id = "huistaak_shopping_list"
    _attr_translation_key = "shopping"
    _attr_icon = "mdi:cart-outline"
    _attr_supported_features = (
        TodoListEntityFeature.CREATE_TODO_ITEM
        | TodoListEntityFeature.UPDATE_TODO_ITEM
        | TodoListEntityFeature.DELETE_TODO_ITEM
    )

    def _find(self, uid: str) -> dict[str, Any] | None:
        for s in self.coordinator.data["shopping"]:
            if str(s["id"]) == uid:
                return s
        return None

    @property
    def todo_items(self) -> list[TodoItem]:
        items: list[TodoItem] = []
        for s in self.coordinator.data["shopping"]:
            description_parts = [
                p for p in (s.get("category", ""), s.get("store", "")) if p
            ]
            items.append(
                TodoItem(
                    uid=str(s["id"]),
                    summary=_shopping_summary(s),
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
        client = self._runtime.client
        checked = item.status == TodoItemStatus.COMPLETED
        # Rename and check are separate API calls; apply both when both changed.
        if item.summary and item.summary != _shopping_summary(current):
            await client.async_rename_shopping(
                current["id"], item.summary, self._member_id
            )
        if checked != bool(current.get("checked")):
            await client.async_check_shopping(current["id"], checked, self._member_id)
        await self.coordinator.async_request_refresh()

    async def async_delete_todo_items(self, uids: list[str]) -> None:
        for uid in uids:
            await self._runtime.client.async_delete_shopping(
                int(uid), self._member_id
            )
        await self.coordinator.async_request_refresh()
