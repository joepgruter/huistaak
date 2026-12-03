"""Constants for the Huistaak integration."""

from datetime import timedelta

from homeassistant.const import Platform

DOMAIN = "huistaak"

PLATFORMS = [Platform.TODO, Platform.SENSOR]

CONF_URL = "url"
CONF_TOKEN = "token"
CONF_DEFAULT_MEMBER = "default_member"

# Options key: {HA user id: Huistaak member id}
USER_MEMBER_MAP = "user_member_map"

DEFAULT_UPDATE_INTERVAL = timedelta(seconds=30)

# API paths
API_PREFIX = "/api/v1"
