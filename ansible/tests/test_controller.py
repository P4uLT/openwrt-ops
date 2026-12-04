import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

CONTROLLER = Path(__file__).resolve().parents[1]
EXAMPLE = CONTROLLER.parent / "examples" / "ansible" / "inventory.yml"
VENDOR = CONTROLLER / "collections" / "vendors" / "ansible_collections"


class ControllerTests(unittest.TestCase):
    def ansible_output(self, cli, *args):
        with tempfile.TemporaryDirectory() as home:
            result = subprocess.run(
                [sys.executable, "-I", "-B", "-m", f"ansible.cli.{cli}", *args],
                cwd=CONTROLLER,
                env={
                    "HOME": home, "PATH": "/usr/bin:/bin", "LC_ALL": "C.UTF-8",
                    "ANSIBLE_CONFIG": str(CONTROLLER / "ansible.cfg"),
                },
                text=True, capture_output=True, timeout=30,
            )
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout

    def test_explicit_example_inventory(self):
        inventory = json.loads(self.ansible_output("inventory", "-i", str(EXAMPLE), "--list"))
        hosts = {
            host for name, group in inventory.items() if name != "_meta"
            for host in group.get("hosts", [])
        }
        self.assertEqual(hosts, {"fixture"})
        self.assertEqual(
            inventory["_meta"]["hostvars"], {"fixture": {"ansible_connection": "local"}},
        )

    def test_pinned_collections_resolve(self):
        listings = json.loads(self.ansible_output("galaxy", "collection", "list", "--format", "json"))
        self.assertEqual(listings[str(VENDOR)]["community.openwrt"]["version"], "1.12.0")
        self.assertEqual(listings[str(VENDOR)]["community.sops"]["version"], "2.5.1")
        module = "community.openwrt.uci"
        docs = json.loads(self.ansible_output("doc", "-t", "module", "--json", module))
        path = Path(docs[module]["doc"]["filename"])
        self.assertTrue(path.is_relative_to(VENDOR / "community" / "openwrt"))
