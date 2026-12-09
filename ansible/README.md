# Ansible task reference

The controller checks verify the local Ansible setup with synthetic inputs.
Use the separate [Molecule lab](../examples/ansible/lab/README.md) to
check native UCI and DNS in a disposable guest. Neither path applies to a
router or needs real inventory, keys, or backups. Keep deployment inputs and
evidence under ignored `private/ansible/`. Keep real age keys in
operator-controlled storage.

Tracked roles keep a README beside their tasks. Each role covers one
functional area of `/etc/config/`: [openwrt_system](roles/openwrt_system/README.md),
[openwrt_network](roles/openwrt_network/README.md),
[openwrt_dhcp](roles/openwrt_dhcp/README.md),
[openwrt_firewall](roles/openwrt_firewall/README.md),
[openwrt_wireless](roles/openwrt_wireless/README.md), and
[openwrt_bgp](roles/openwrt_bgp/README.md).
The QEMU lab converges `openwrt_system`, `openwrt_firewall` and
`openwrt_wireless` against synthetic fixtures; the other roles have no guest
proof yet.

## Run the offline controller checks

From the repository root, install the pinned tools and controller dependencies.
These setup commands may download dependencies:

```sh
mise install
mise exec -- task ansible:setup
```

After setup, verify the controller without downloading dependencies:

```sh
MISE_OFFLINE=1 mise exec -- task ansible:verify
```

Root `task verify` runs the same controller checks alongside the Go checks
and public fixtures. It needs cached Go modules from [local setup](../README.md#install).
It does not run or install the lab, and does not require Podman or a lab image.
The controller checks do not qualify an image or router.

## Setup tasks

From the repository root, run `mise exec -- task --list` to list public tasks.
The [Ansible Taskfile](../.taskfiles/ansible.yml) runs its recipes in `ansible/`.

| Task | Recipe | Installs |
| --- | --- | --- |
| `ansible:deps` | `uv sync` | The locked controller virtual environment. |
| `ansible:galaxy` | `uv run ansible-galaxy collection install -r requirements.yml -p collections/vendors` | The pinned controller collections. |
| `ansible:setup` | `ansible:deps`, then `ansible:galaxy` | The controller and its collections. |
| `ansible:lab-deps` | `uv sync --group lab` | The controller with the optional, locked Molecule group. |
| `ansible:lab-galaxy` | `uv run ansible-galaxy collection install -r ../examples/ansible/lab/requirements.yml -p collections/vendors` | The lab's pinned Podman connection collection. |

## Check tasks

Run these tasks as `MISE_OFFLINE=1 mise exec -- task TASK_NAME` from the
repository root. The QEMU lab task also needs a KVM-capable host and a
cached lab image; see the [QEMU lab guide](../examples/ansible/lab/README.md#run-the-qemu-lab). Replace `TASK_NAME` with a name in the table. The recipes
below show what Task runs in `ansible/`. Use Task instead of invoking a
recipe alone to retain its environment and preconditions.

| Task | Recipe | What it checks |
| --- | --- | --- |
| `ansible:syntax` | `uv run ansible-playbook --syntax-check -i ../examples/ansible/inventory.yml playbooks/verify.yml` and `uv run ansible-playbook --syntax-check -i ../examples/ansible/inventory.yml playbooks/oper/sops_canary_check.yml` | Both playbooks parse against the synthetic inventory. No play runs. |
| `ansible:lint` | `uv run ansible-lint playbooks/` | Both controller playbooks pass the repository's lint rules with the synthetic inventory. |
| `ansible:canary` | `uv run python -I -B -m unittest discover -s tests -p test_canary.py -v` | Each of two temporary age keys decrypts a SOPS fixture through Ansible. Without a key, decryption fails. |
| `ansible:run` | `uv run ansible-playbook -i ../examples/ansible/inventory.yml playbooks/verify.yml` | Ansible runs on the one local fixture. Expect `ok=3 changed=0 failed=0`. |
| `ansible:verify` | `syntax`, `lint`, `canary`, and `run`, then `uv run python -I -B -m unittest discover -s tests -p test_controller.py -v` | The controller checks pass. The unit tests also verify inventory, collection versions, and module discovery. |
| `ansible:lab-lint` | `uv run ansible-lint molecule/openwrt ../examples/ansible/lab/roles` | The scenario and fixture role pass lint. This task does not start a guest. |
| `ansible:lab` | `build:bin` and `ansible:lab-lint` as prerequisites, then `uv run --group lab molecule test --scenario-name openwrt` | The frozen [Podman lab gate](../examples/ansible/lab/README.md#run-the-podman-lab) checks guest isolation, convergence, recovery, and cleanup. |
| `ansible:lab-qemu-lint` | `uv run ansible-lint molecule/openwrt_qemu roles/` | The QEMU scenario and every tracked role pass lint. This task does not start a guest. |
| `ansible:lab-qemu` | `ansible:lab-qemu-lint` as a prerequisite, then `uv run --group lab molecule test --scenario-name openwrt_qemu` | The opt-in [QEMU lab gate](../examples/ansible/lab/README.md#run-the-qemu-lab) boots one disposable OpenWrt VM, converges the system, firewall and wireless roles on synthetic fixtures, and destroys the guest. |

Checks use `UV_OFFLINE=true`, `UV_FROZEN=true`, `UV_NO_SYNC=true`, and
`UV_PYTHON_DOWNLOADS=never`. The play and lint recipes use the repository's
`ansible.cfg`. Lint takes the synthetic inventory from `ANSIBLE_INVENTORY`.
The lab lint task also sets `ANSIBLE_ROLES_PATH` to the fixture role directory.
The live lab uses only its own generated inventory.

Checks never install tools or collections. If an Ansible install prerequisite
is missing, Task stops and names the setup task to run. The controller checks require
`ansible:setup`. Both lab checks also require `ansible:lab-deps` and
`ansible:lab-galaxy`. Before running `ansible:lab`, follow the lab's
[Podman prerequisites and image setup](../examples/ansible/lab/README.md#prepare-a-rootless-linux-controller).

## Controller files

| File | Consumer and purpose |
| --- | --- |
| [`pyproject.toml`](pyproject.toml), [`uv.lock`](uv.lock), [`.python-version`](.python-version), and [`mise.toml`](../mise.toml) | `mise` and `uv` select the pinned tools and Python version. `uv sync` installs dependencies from the hashed lock. |
| [`requirements.yml`](requirements.yml) | `ansible:galaxy` installs `community.openwrt` 1.12.0 and `community.sops` 2.5.1. |
| [`ansible.cfg`](ansible.cfg) and [`config/ansible.cfg`](config/ansible.cfg) | Ansible uses the repository config and its relative vendor paths. Commands select inventories explicitly. |
| [`.ansible-lint`](.ansible-lint) and [`.yamllint`](.yamllint) | `ansible:lint` and `ansible:lab-lint` use the repository lint configuration. |
| [`playbooks/verify.yml`](playbooks/verify.yml) | `ansible:syntax` checks the playbook and `ansible:run` executes it using the [synthetic local inventory](../examples/ansible/inventory.yml). |
| [`playbooks/oper/sops_canary_check.yml`](playbooks/oper/sops_canary_check.yml) and [`tests/test_canary.py`](tests/test_canary.py) | `ansible:syntax` checks the playbook. `ansible:canary` runs the test, which executes the playbook on a temporary copy of the inventory. |
| [`tests/test_controller.py`](tests/test_controller.py) | `ansible:verify` runs the test against the synthetic inventory and installed vendor tree. |

Setup stores the virtual environment in `ansible/.venv/` and the installed
collections in `ansible/collections/vendors/`. Git ignores both directories.

## Dependency choices

- [ansible-lint 26.11.1](https://pypi.org/project/ansible-lint/26.11.1/)
  supports the pinned Python 3.14 and ansible-core 2.21 controller.
- [community.openwrt 1.12.0](https://galaxy.ansible.com/ui/repo/published/community/openwrt/)
  declares no Galaxy dependencies and uses GPL-3.0-or-later. Its
  [maintenance policy](https://github.com/ansible-collections/community.openwrt/blob/1.12.0/MAINTENANCE.md)
  ties major releases to OpenWrt release cycles. Its UCI module requires
  ansible-core 2.19 or later and target-side ucode with `fs`, `uci`, and
  `ubus`. The controller gate checks discovery. The lab runs the module.
- [community.sops 2.5.1](https://galaxy.ansible.com/ui/repo/published/community/sops/)
  supplies the controller-side vars plugin for the canary. The manifest
  declares no Galaxy dependencies and lists GPL-3.0-or-later and BSD-2-Clause.
  The plugin requires ansible-core 2.15 or later and SOPS on the controller.
  This release fixes whitespace handling in decrypted YAML block scalars.
- Molecule 26.11.1 and `containers.podman` 1.21.2 are lab-only dependencies.
  See the [scenario file reference](../examples/ansible/lab/reference.md).
