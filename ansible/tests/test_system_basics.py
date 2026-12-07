"""Offline contract tests for the system-basics planner filter.

The planner is pure controller-side logic: it turns a typed native snapshot
and a synthetic desired state into option-level changes, or refuses with a
stable reason code. These tests never contact a guest, a router, or the
network, and they use synthetic values only.
"""

import importlib.util
import unittest
from pathlib import Path

FILTER_PATH = (
    Path(__file__).resolve().parents[1]
    / "roles" / "openwrt_system_basics" / "filter_plugins" / "system_basics.py"
)


def load_planner():
    spec = importlib.util.spec_from_file_location("system_basics", FILTER_PATH)
    if spec is None or spec.loader is None:
        raise RuntimeError(f"cannot load planner from {FILTER_PATH}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


RELEASE = "25.12.6"


def snapshot(*, system=None, ntp=None, pending="", release=RELEASE):
    sections = []
    if system is not None:
        sections.append({"selector": "@system[0]", "type": "system", "options": system})
    if ntp is not None:
        sections.append({"selector": "ntp", "type": "timeserver", "options": ntp})
    return {
        "release": release,
        "sections": sections,
        "pending": pending,
        "raw_sha256": "ab" * 32,
    }


def desired(**overrides):
    base = {
        "hostname": "lab-guest",
        "zonename": "UTC",
        "timezone": "UTC",
        "ntp": {"policy": "preserve"},
    }
    base.update(overrides)
    return base


class PlannerLoadTests(unittest.TestCase):
    def test_filter_module_exists_and_registers(self):
        planner = load_planner()
        self.assertTrue(callable(planner.plan_system_basics))
        self.assertIn("plan_system_basics", planner.FilterModule().filters())


class PlanTests(unittest.TestCase):
    def setUp(self):
        self.planner = load_planner()

    def test_plan_preserve_is_option_scoped(self):
        snap = snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"})
        result = self.planner.plan_system_basics(
            snap, desired(hostname="lab-guest", zonename="Europe/Brussels",
                          timezone="CET-1CEST,M3.5.0,M10.5.0/3"))
        self.assertEqual(result["baseline_sha256"], snap["raw_sha256"])
        self.assertEqual(
            [(c["section"], c["option"]) for c in result["changes"]],
            [("@system[0]", "hostname"), ("@system[0]", "zonename"),
             ("@system[0]", "timezone")],
        )
        for change in result["changes"]:
            self.assertEqual(sorted(change), ["after", "before", "option", "section"])
        hostname = result["changes"][0]
        self.assertEqual(hostname["before"], "OpenWrt")
        self.assertEqual(hostname["after"], "lab-guest")
        zonename = result["changes"][1]
        self.assertIsNone(zonename["before"])
        self.assertEqual(zonename["after"], "Europe/Brussels")
        # Preserve mode never touches any ntp option.
        self.assertNotIn("ntp", [c["section"] for c in result["changes"]])

    def test_static_client_uses_an_ordered_list(self):
        snap = snapshot(system={"hostname": "OpenWrt"},
                        ntp={"enabled": "0", "utc_time_enabled": "1"})
        servers = ["192.0.2.10", "192.0.2.11", "192.0.2.12"]
        result = self.planner.plan_system_basics(
            snap, desired(ntp={"policy": "static_client", "servers": servers}))
        ntp_changes = [c for c in result["changes"] if c["section"] == "ntp"]
        self.assertEqual(
            [(c["option"], c["before"], c["after"]) for c in ntp_changes],
            [("enable_server", None, "0"), ("enabled", "0", "1"),
             ("server", None, servers), ("use_dhcp", None, "0")],
        )
        # The server list keeps the exact approved order.
        server = next(c for c in ntp_changes if c["option"] == "server")
        self.assertEqual(server["after"], servers)

    def test_equal_state_has_no_operations(self):
        snap = snapshot(system={"hostname": "lab-guest", "zonename": "UTC",
                                "timezone": "UTC"},
                        ntp={"enabled": "1", "utc_time_enabled": "1"})
        result = self.planner.plan_system_basics(snap, desired())
        self.assertEqual(result["changes"], [])
        self.assertEqual(result["baseline_sha256"], snap["raw_sha256"])

    def test_manual_proven_timezone_pair_is_accepted(self):
        # The bounded manual pass proved Etc/GMT-3 with the fixed POSIX
        # rule <+03>-3 on the 25.12.6 x86-64 image.
        snap = snapshot(system={"hostname": "OpenWrt", "zonename": "UTC",
                                "timezone": "UTC"},
                        ntp={"enabled": "1"})
        result = self.planner.plan_system_basics(
            snap, desired(hostname="OpenWrt", zonename="Etc/GMT-3",
                          timezone="<+03>-3"))
        self.assertEqual(
            [(c["option"], c["before"], c["after"]) for c in result["changes"]],
            [("zonename", "UTC", "Etc/GMT-3"),
             ("timezone", "UTC", "<+03>-3")])

    def test_static_client_equal_state_has_no_operations(self):
        servers = ["192.0.2.10"]
        snap = snapshot(system={"hostname": "lab-guest", "zonename": "UTC",
                                "timezone": "UTC"},
                        ntp={"enabled": "1", "use_dhcp": "0", "enable_server": "0",
                             "server": servers})
        result = self.planner.plan_system_basics(
            snap, desired(ntp={"policy": "static_client", "servers": servers}))
        self.assertEqual(result["changes"], [])

    def test_preserve_keeps_dhcp_peer_list_untouched(self):
        # Preserve observes without changing any NTP option, even when the
        # baseline uses DHCP-provided peers.
        snap = snapshot(system={"hostname": "lab-guest", "zonename": "UTC",
                                "timezone": "UTC"},
                        ntp={"enabled": "1", "use_dhcp": "1"})
        result = self.planner.plan_system_basics(snap, desired())
        self.assertEqual(result["changes"], [])


class NativeSnapshotTests(unittest.TestCase):
    def test_native_rows_keep_ordered_lists_and_detect_duplicate_system(self):
        planner = load_planner()
        rows = {
            "cfg001": {".anonymous": True, ".type": "system", "hostname": "fixture"},
            "ntp": {".anonymous": False, ".type": "timeserver", "server": ["b", "a"]},
        }
        snap = planner.native_snapshot(rows, RELEASE, "", "ab" * 32)
        self.assertEqual(snap["sections"], [
            {"selector": "@system[0]", "type": "system", "options": {"hostname": "fixture"}},
            {"selector": "ntp", "type": "timeserver", "options": {"server": ["b", "a"]}},
        ])
        rows["second"] = {".anonymous": False, ".type": "system"}
        with self.assertRaisesRegex(planner.Rejected, "invalid_section"):
            planner.plan_system_basics(planner.native_snapshot(rows, RELEASE, "", "ab" * 32), desired())

    def test_staged_readback_does_not_allow_unplanned_changes(self):
        planner = load_planner()
        before = snapshot(system={"hostname": "old", "ttylogin": "0"}, ntp={"enabled": "1"})
        changes = [{"section": "@system[0]", "option": "hostname", "before": "old", "after": "new"}]
        expected = planner.expected_sections(before["sections"], changes)
        self.assertEqual(expected[0]["options"], {"hostname": "new", "ttylogin": "0"})
        self.assertEqual(expected[1]["options"], {"enabled": "1"})
        self.assertEqual(before["sections"][0]["options"]["hostname"], "old")


class RefusalTests(unittest.TestCase):
    def setUp(self):
        self.planner = load_planner()

    def assert_refused(self, snap, want, message_frag=None):
        with self.assertRaises(self.planner.Rejected) as ctx:
            self.planner.plan_system_basics(snap, desired())
        self.assertEqual(ctx.exception.reason, want)
        if message_frag is not None:
            self.assertIn(message_frag, str(ctx.exception))
        return ctx.exception

    def test_unsupported_release_is_refused(self):
        for release in ["24.10.4", "25.12.7", "26.1.0", "", "25.12"]:
            with self.subTest(release=release):
                self.assert_refused(
                    snapshot(system={"hostname": "OpenWrt"}, release=release),
                    "unsupported_release")

    def test_absent_system_section_is_refused(self):
        self.assert_refused(snapshot(ntp={"enabled": "1"}), "invalid_section")

    def test_duplicate_system_section_is_refused(self):
        snap = snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"})
        snap["sections"].append(
            {"selector": "@system[1]", "type": "system", "options": {}})
        self.assert_refused(snap, "invalid_section")

    def test_absent_ntp_section_is_refused(self):
        self.assert_refused(snapshot(system={"hostname": "OpenWrt"}),
                            "invalid_section")

    def test_wrong_typed_ntp_section_is_refused(self):
        snap = snapshot(system={"hostname": "OpenWrt"})
        snap["sections"] = [
            {"selector": "@system[0]", "type": "system",
             "options": {"hostname": "OpenWrt"}},
            {"selector": "ntp", "type": "clockserver", "options": {}},
        ]
        self.assert_refused(snap, "invalid_section")

    def test_duplicate_ntp_section_is_refused(self):
        snap = snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"})
        snap["sections"].append(
            {"selector": "ntp", "type": "timeserver", "options": {}})
        self.assert_refused(snap, "invalid_section")

    def test_non_string_option_value_is_refused(self):
        self.assert_refused(
            snapshot(system={"hostname": ["OpenWrt"]}, ntp={"enabled": "1"}),
            "invalid_section")

    def test_ntp_server_active_blocks_static_client(self):
        snap = snapshot(system={"hostname": "OpenWrt"},
                        ntp={"enabled": "1", "enable_server": "1"})
        with self.assertRaises(self.planner.Rejected) as ctx:
            self.planner.plan_system_basics(
                snap, desired(ntp={"policy": "static_client",
                                   "servers": ["192.0.2.10"]}))
        self.assertEqual(ctx.exception.reason, "ntp_server_active")

    def test_nonempty_staging_is_refused(self):
        self.assert_refused(
            snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"},
                     pending="system.@system[0].hostname=drift"),
            "staged_conflict")

    def test_unknown_desired_field_is_refused(self):
        with self.assertRaises(self.planner.Rejected) as ctx:
            self.planner.plan_system_basics(
                snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"}),
                desired(gateway="10.0.2.1"))
        self.assertEqual(ctx.exception.reason, "invalid_input")
        self.assertNotIn("10.0.2.1", str(ctx.exception))

    def test_missing_desired_field_is_refused(self):
        for field in ["hostname", "zonename", "timezone", "ntp"]:
            with self.subTest(field=field):
                want = desired()
                del want[field]
                with self.assertRaises(self.planner.Rejected) as ctx:
                    self.planner.plan_system_basics(
                        snapshot(system={"hostname": "OpenWrt"},
                                 ntp={"enabled": "1"}),
                        want)
                self.assertEqual(ctx.exception.reason, "invalid_input")

    def test_scalar_list_confusion_is_refused(self):
        # servers must be a list, never a scalar.
        with self.assertRaises(self.planner.Rejected) as ctx:
            self.planner.plan_system_basics(
                snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"}),
                desired(ntp={"policy": "static_client", "servers": "192.0.2.10"}))
        self.assertEqual(ctx.exception.reason, "invalid_input")
        # preserve mode must not carry a servers list.
        with self.assertRaises(self.planner.Rejected) as ctx:
            self.planner.plan_system_basics(
                snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"}),
                desired(ntp={"policy": "preserve", "servers": ["192.0.2.10"]}))
        self.assertEqual(ctx.exception.reason, "invalid_input")

    def test_invalid_hostname_is_refused(self):
        for hostname in ["", "Bad Host", "bad_host", "-lead", "trail-",
                         "a" * 64, "x.y" * 32]:
            with self.subTest(hostname=hostname[:8]):
                with self.assertRaises(self.planner.Rejected) as ctx:
                    self.planner.plan_system_basics(
                        snapshot(system={"hostname": "OpenWrt"},
                                 ntp={"enabled": "1"}),
                        desired(hostname=hostname))
                self.assertEqual(ctx.exception.reason, "invalid_input")

    def test_unvalidated_timezone_pair_is_refused(self):
        pairs = [
            ("Mars/Phobos", "Mars"),          # unknown zone name
            ("UTC", "EST"),                   # zone/rule mismatch
            ("Europe/Brussels", "UTC"),       # zone/rule mismatch
            ("UTC", ""),                      # empty rule
        ]
        for zonename, timezone in pairs:
            with self.subTest(zonename=zonename):
                with self.assertRaises(self.planner.Rejected) as ctx:
                    self.planner.plan_system_basics(
                        snapshot(system={"hostname": "OpenWrt"},
                                 ntp={"enabled": "1"}),
                        desired(zonename=zonename, timezone=timezone))
                self.assertEqual(ctx.exception.reason, "invalid_input")

    def test_invalid_or_duplicate_peers_are_refused(self):
        for servers in [[], ["not-an-ip"], ["192.0.2.10", "192.0.2.10"],
                        ["192.0.2.10", ""], ["999.0.2.1"]]:
            with self.subTest(servers=servers):
                with self.assertRaises(self.planner.Rejected) as ctx:
                    self.planner.plan_system_basics(
                        snapshot(system={"hostname": "OpenWrt"},
                                 ntp={"enabled": "1"}),
                        desired(ntp={"policy": "static_client",
                                     "servers": servers}))
                self.assertEqual(ctx.exception.reason, "invalid_input")

    def test_unknown_ntp_policy_is_refused(self):
        with self.assertRaises(self.planner.Rejected) as ctx:
            self.planner.plan_system_basics(
                snapshot(system={"hostname": "OpenWrt"}, ntp={"enabled": "1"}),
                desired(ntp={"policy": "dhcp"}))
        self.assertEqual(ctx.exception.reason, "invalid_input")


if __name__ == "__main__":
    unittest.main()
