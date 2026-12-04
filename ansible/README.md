# Verify the Ansible controller

From the repository root, install the pinned tools, then provision the
controller. These setup commands may download dependencies:

```sh
mise install
mise exec -- task ansible:setup
```

Setup runs `ansible:deps` (`uv sync` in `ansible/`) and
`ansible:galaxy` (install the collections in [requirements.yml](requirements.yml)).
The installed environment and vendors live in ignored `ansible/.venv/` and
`ansible/collections/vendors/`. The Python dependencies are pinned and
hash-locked in [uv.lock](uv.lock); the command-line tools are pinned in
[mise.toml](../mise.toml).

After setup, verify without downloading dependencies:

```sh
MISE_OFFLINE=1 mise exec -- task ansible:verify
```

The root `task verify` includes the same Ansible gate alongside the Go checks.
Use `task --list` to discover the tasks or run an individual check:

| Task | Check |
| --- | --- |
| `ansible:syntax` | Syntax-check both project playbooks. |
| `ansible:lint` | Check project playbooks with the pinned ansible-lint and repo configuration. |
| `ansible:canary` | Load encrypted group variables with Ansible, once with each temporary age key and once without a key. The no-key run must fail at decryption. |
| `ansible:run` | Run the verification play locally and check the synthetic inventory. |
| `ansible:verify` | Run all four checks and check inventory and vendor discovery. |

The checks use only the [public synthetic inventory](../examples/ansible/).
The canary works on a temporary copy with freshly generated keys. No real
inventory, key, or backup is required. There is no apply task, and the
checks do not qualify a router or image. Keep deployment data and evidence
under ignored `private/ansible/`, and keep actual age keys in
operator-controlled storage.

## Dependency choices

- [ansible-lint 26.11.1](https://pypi.org/project/ansible-lint/26.11.1/)
  checks both playbooks. This release supports the existing Python 3.14
  and ansible-core 2.21 controller.
- [community.openwrt 1.12.0](https://galaxy.ansible.com/ui/repo/published/community/openwrt/)
  is a candidate for native UCI operations. Its released manifest declares
  no Galaxy dependencies and a GPL-3.0-or-later license. Its
  [maintenance policy](https://github.com/ansible-collections/community.openwrt/blob/1.12.0/MAINTENANCE.md)
  ties major releases to OpenWrt release cycles. Its UCI module requires
  ansible-core 2.19 or later on the controller and OpenWrt's ucode runtime
  with `fs`, `uci`, and `ubus` on the target. The gate checks plugin
  discovery only; it never runs the module.
- [community.sops 2.5.1](https://galaxy.ansible.com/ui/repo/published/community/sops/)
  supplies the vars plugin used by the canary. Its released manifest
  declares no Galaxy dependencies and GPL-3.0-or-later and BSD-2-Clause
  licenses. The plugin works with ansible-core 2.15 or later and the pinned
  SOPS binary on the controller. This release fixes whitespace handling
  in decrypted YAML block scalars. It does not run on the target.
