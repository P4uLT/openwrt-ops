import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

CONTROLLER = Path(__file__).resolve().parents[1]
EXAMPLE = CONTROLLER.parent / "examples" / "ansible" / "inventory.yml"
PLAYBOOK = CONTROLLER / "playbooks" / "oper" / "sops_canary_check.yml"


class CanaryTests(unittest.TestCase):
    def test_recipient_keys_are_independent(self):
        sops = shutil.which("sops")
        keygen = shutil.which("age-keygen")
        self.assertIsNotNone(sops, "Install the pinned tools with mise install.")
        self.assertIsNotNone(keygen, "Install the pinned tools with mise install.")

        with tempfile.TemporaryDirectory(prefix="sops canary ") as temp:
            scratch = Path(temp)
            config = scratch / "sops.yaml"
            config.write_text("{}\n", encoding="utf-8")
            inventory = scratch / EXAMPLE.name
            shutil.copyfile(EXAMPLE, inventory)
            groups = scratch / "group_vars" / "all"
            groups.mkdir(parents=True)
            encrypted = groups / "canary.sops.yml"

            def run(tool, *args, home="setup", extra_env=None, stdin=None):
                local_home = scratch / home
                local_home.mkdir(mode=0o700, exist_ok=True)
                env = {
                    "PATH": "/usr/bin:/bin",
                    "LC_ALL": "C.UTF-8",
                    "HOME": str(local_home),
                    "XDG_CONFIG_HOME": str(local_home),
                    **(extra_env or {}),
                }
                return subprocess.run(
                    [tool, *args], cwd=scratch, env=env, input=stdin,
                    capture_output=True, timeout=30,
                )

            identities = [scratch / "primary.key", scratch / "recovery.key"]
            recipients = []
            for identity in identities:
                self.assertEqual(run(keygen, "-o", str(identity)).returncode, 0)
                public = run(keygen, "-y", str(identity))
                self.assertEqual(public.returncode, 0)
                recipients.append(public.stdout.decode("ascii").strip())
            self.assertEqual(len(set(recipients)), 2, "identities must be distinct")

            sealed = run(
                sops, "--config", str(config), "encrypt", "--filename-override",
                encrypted.name, "--age", ",".join(recipients),
                "--input-type", "yaml", "--output-type", "yaml",
                stdin=b"sops_canary: synthetic-fixture\n",
            )
            self.assertEqual(sealed.returncode, 0, "synthetic encryption failed")
            encrypted.write_bytes(sealed.stdout)

            def play(home, identity=None):
                env = {
                    "ANSIBLE_CONFIG": str(CONTROLLER / "ansible.cfg"),
                    "ANSIBLE_SOPS_BINARY": sops,
                    "ANSIBLE_SOPS_CONFIG_PATH": str(config),
                }
                if identity is not None:
                    env["SOPS_AGE_KEY_FILE"] = str(identity)
                return run(
                    sys.executable, "-I", "-B", "-m", "ansible.cli.playbook",
                    "-i", str(inventory), str(PLAYBOOK), home=home, extra_env=env,
                )

            for identity in identities:
                with self.subTest(identity=identity.stem):
                    result = play(identity.stem, identity)
                    self.assertEqual(result.returncode, 0, "Ansible could not load the canary")
                    self.assertIn(b"ok=1", result.stdout, "canary assertion did not run")
            result = play("no-key")
            self.assertNotEqual(result.returncode, 0, "Ansible loaded the canary without a key")
            self.assertIn(
                b"Failed to get the data key", result.stdout + result.stderr,
                "Ansible failed for a reason other than canary decryption",
            )
