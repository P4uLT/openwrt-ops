"""Offline planner for the guarded system-basics option changes.

This module is pure controller-side logic. It accepts a typed native
snapshot and a synthetic desired state and returns option-level changes, or
refuses with a stable reason code and no input values in the error output.
It never contacts a guest, a router, or the network.

Snapshot shape (from ``community.openwrt.uci`` reads over SSH):

    {
        "release": "25.12.6",
        "sections": [
            {"selector": "@system[0]", "type": "system",
             "options": {"hostname": "OpenWrt"}},
            {"selector": "ntp", "type": "timeserver",
             "options": {"enabled": "1", "utc_time_enabled": "1"}},
        ],
        "pending": "",          # `uci changes system` output, empty when clean
        "raw_sha256": "<hex>",  # committed /etc/config/system hash
    }

Desired shape (synthetic only):

    {"hostname": str, "zonename": str, "timezone": str,
     "ntp": {"policy": "preserve"}
     | {"policy": "static_client", "servers": [str, ...]}}
"""

import ipaddress
import re
from copy import deepcopy

# Only the pinned lab release is supported; anything else is refused rather
# than guessed. Timezone pairs are validated against this release's
# OpenWrt/LuCI data: UTC plus one documented non-UTC pair for the synthetic
# case. An unverified pair is rejected instead of guessed.
SUPPORTED_RELEASES = frozenset({"25.12.6"})
TIMEZONE_PAIRS = {
    "UTC": "UTC",
    # Proven by the bounded manual pass on the 25.12.6 x86-64 image
    # (fixed POSIX offset, no DST ambiguity).
    "Etc/GMT-3": "<+03>-3",
    "Europe/Brussels": "CET-1CEST,M3.5.0,M10.5.0/3",
}

# Managed ntp options for the static-client policy, in stable emit order.
NTP_STATIC_OPTIONS = {
    "enable_server": "0",
    "enabled": "1",
    "server": None,  # the ordered peer list fills this at plan time
    "use_dhcp": "0",
}

_HOSTNAME_LABEL = re.compile(r"^[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?$")
_MAX_HOSTNAME = 63


class Rejected(Exception):
    """Refusal with a stable reason code and no input values in the text."""

    def __init__(self, reason, detail):
        super().__init__(f"{reason}: {detail}")
        self.reason = reason


def _typed_value(key, value):
    # UCI multi-value options read back as lists; only the known list-type
    # option accepts one, and only of strings.
    if isinstance(value, str):
        return True
    return key == "server" and isinstance(value, list) and all(
        isinstance(item, str) for item in value)


def _valid_hostname(value):
    if not isinstance(value, str) or not 0 < len(value) <= _MAX_HOSTNAME:
        return False
    return all(_HOSTNAME_LABEL.match(label) for label in value.split("."))


def _valid_peer(value):
    if not isinstance(value, str) or not value:
        return False
    try:
        ipaddress.ip_address(value)
    except ValueError:
        return False
    return True


def _snapshot_sections(snapshot):
    if not isinstance(snapshot, dict):
        raise Rejected("invalid_section", "snapshot is not a mapping")
    release = snapshot.get("release")
    if release not in SUPPORTED_RELEASES:
        raise Rejected("unsupported_release", "release is not a supported pin")
    sections = snapshot.get("sections")
    if not isinstance(sections, list):
        raise Rejected("invalid_section", "sections is not a list")
    system = [s for s in sections
              if isinstance(s, dict) and s.get("type") == "system"]
    # The native NTP client policy lives in the named 'ntp' section of type
    # 'timeserver' inside /etc/config/system; identify it by that name.
    ntp = [s for s in sections
           if isinstance(s, dict) and s.get("selector") == "ntp"]
    if len(system) != 1 or len(ntp) != 1:
        raise Rejected("invalid_section",
                       "expected exactly one system and one ntp section")
    if ntp[0].get("type") != "timeserver":
        raise Rejected("invalid_section", "the ntp section type is not native")
    for section in system + ntp:
        if not isinstance(section.get("selector"), str):
            raise Rejected("invalid_section", "section selector is not text")
        options = section.get("options")
        if not isinstance(options, dict) or not all(
                isinstance(key, str) and _typed_value(key, value)
                for key, value in options.items()):
            raise Rejected("invalid_section", "section options are not typed")
    pending = snapshot.get("pending")
    if not isinstance(pending, str):
        raise Rejected("invalid_section", "pending state is not text")
    if pending != "":
        raise Rejected("staged_conflict", "staged system changes exist")
    return system[0], ntp[0]


def _desired_input(desired):
    if not isinstance(desired, dict):
        raise Rejected("invalid_input", "desired state is not a mapping")
    allowed = {"hostname", "zonename", "timezone", "ntp"}
    if set(desired) != allowed:
        raise Rejected("invalid_input", "desired fields are not the contract set")
    hostname = desired["hostname"]
    if not _valid_hostname(hostname):
        raise Rejected("invalid_input", "hostname is not a valid name")
    zonename = desired["zonename"]
    timezone = desired["timezone"]
    if not isinstance(zonename, str) or not isinstance(timezone, str):
        raise Rejected("invalid_input", "timezone fields are not text")
    if TIMEZONE_PAIRS.get(zonename) != timezone:
        raise Rejected("invalid_input", "timezone pair is not release-validated")
    ntp = desired["ntp"]
    if not isinstance(ntp, dict) or "policy" not in ntp:
        raise Rejected("invalid_input", "ntp policy is missing")
    policy = ntp["policy"]
    if policy == "preserve":
        if set(ntp) != {"policy"}:
            raise Rejected("invalid_input", "preserve mode carries no options")
    elif policy == "static_client":
        if set(ntp) != {"policy", "servers"}:
            raise Rejected("invalid_input",
                           "static client requires exactly the peer list")
        servers = ntp["servers"]
        if not isinstance(servers, list) or not servers:
            raise Rejected("invalid_input", "peers must be a nonempty list")
        if not all(_valid_peer(peer) for peer in servers):
            raise Rejected("invalid_input", "a peer is not a valid address")
        if len(set(servers)) != len(servers):
            raise Rejected("invalid_input", "a peer is duplicated")
    else:
        raise Rejected("invalid_input", "ntp policy is not supported")
    return hostname, zonename, timezone, ntp


def plan_system_basics(snapshot, desired):
    """Return ``{"baseline_sha256", "changes"}`` or refuse with a reason."""
    system, ntp = _snapshot_sections(snapshot)
    hostname, zonename, timezone, ntp_desired = _desired_input(desired)

    changes = []
    system_options = system["options"]
    for option, after in (("hostname", hostname), ("zonename", zonename),
                          ("timezone", timezone)):
        before = system_options.get(option)
        if before != after:
            changes.append({"section": system["selector"], "option": option,
                            "before": before, "after": after})

    if ntp_desired["policy"] == "static_client":
        if ntp["options"].get("enable_server") == "1":
            raise Rejected("ntp_server_active",
                           "the device already serves NTP")
        ntp_options = ntp["options"]
        wanted = dict(NTP_STATIC_OPTIONS)
        wanted["server"] = list(ntp_desired["servers"])
        for option in sorted(wanted):
            after = wanted[option]
            before = ntp_options.get(option)
            if option == "server":
                before = list(before) if isinstance(before, list) else before
                if before == after:
                    continue
            if before != after:
                changes.append({"section": ntp["selector"], "option": option,
                                "before": before, "after": after})

    return {"baseline_sha256": snapshot.get("raw_sha256"), "changes": changes}


def native_snapshot(rows, release, pending, raw_sha256):
    """Normalize typed UCI data from ubus without parsing `uci show` text."""
    sections, counts = [], {}
    for name, row in rows.items():
        kind = row[".type"]
        index = counts.get(kind, 0)
        counts[kind] = index + 1
        sections.append({
            "selector": f"@{kind}[{index}]" if row[".anonymous"] else name,
            "type": kind,
            "options": {key: value for key, value in row.items() if not key.startswith(".")},
        })
    return {"sections": sections, "release": release, "pending": pending, "raw_sha256": raw_sha256}


def expected_sections(sections, changes):
    """Predict option-level deltas, preserving the rest for readback."""
    expected = deepcopy(sections)
    options = {section["selector"]: section["options"] for section in expected}
    for change in changes:
        options[change["section"]][change["option"]] = change["after"]
    return expected


class FilterModule:
    def filters(self):
        return {
            "plan_system_basics": plan_system_basics,
            "openwrt_system_basics_snapshot": native_snapshot,
            "openwrt_system_basics_expected_sections": expected_sections,
        }
