# Lab file reference

Reference for the files behind both Molecule scenarios. The
[run guide](README.md) explains how to run them; the
[boundaries page](boundaries.md) explains what each guest proves.

## Podman scenario inputs

Files under this directory, consumed by the `openwrt` scenario in
[`ansible/molecule/openwrt/`](../../../ansible/molecule/openwrt/):

| File | Consumer and purpose |
| --- | --- |
| [`image.json`](image.json) | `podman pull` uses the listed digest. The create phase reads the pin to check the cached release, platform, and image identity. |
| [`requirements.yml`](requirements.yml) | `ansible:lab-galaxy` installs the pinned Podman connection collection. |
| [`fixtures/seed.uci`](fixtures/seed.uci) | The prepare phase and recovery tests load this starting `dhcp` package. |
| [`fixtures/baseline.json`](fixtures/baseline.json) and [`fixtures/converged.json`](fixtures/converged.json) | `migration plan --baseline` uses the first file for the seed and the second for the converged state. Both record ownership. |
| [`fixtures/desired.json`](fixtures/desired.json) | `migration plan --desired` reads the requested records and explicit deletion. |
| [`fixtures/seed.show`](fixtures/seed.show) and [`fixtures/converged.show`](fixtures/converged.show) | The scenario checks native `uci show dhcp` against these expected outputs before planning and after apply. The checks include unmanaged sections and list order. |
| [`roles/openwrt_records/tasks/main.yml`](roles/openwrt_records/tasks/main.yml) and [`roles/openwrt_records/handlers/main.yml`](roles/openwrt_records/handlers/main.yml) | The apply step runs the fixture-only role. The tasks stage and commit typed UCI changes. The handler reloads dnsmasq after a changed commit. |

## Podman scenario files

`ansible:lab` runs the Ansible-native scenario with no Molecule runtime
driver.

| File | Consumer and purpose |
| --- | --- |
| [`molecule.yml`](../../../ansible/molecule/openwrt/molecule.yml) | `molecule test --scenario-name openwrt` reads the phase sequence and Ansible settings. |
| [`vars/main.yml`](../../../ansible/molecule/openwrt/vars/main.yml) | Phase playbooks load the fixture paths, scratch paths, and image pin. |
| [`create.yml`](../../../ansible/molecule/openwrt/create.yml) | **Create** checks the cached release and initialized Open Container Initiative (OCI) runtime specification. It starts only the owned guest. |
| [`prepare.yml`](../../../ansible/molecule/openwrt/prepare.yml) | **Prepare** loads the seed, adjusts the guest's dnsmasq init script, and checks loopback DNS. Only this phase adjusts the script. |
| [`converge.yml`](../../../ansible/molecule/openwrt/converge.yml) | **Converge** runs [`migration plan --output`](../../../docs/cli-reference.md#migration-artifacts) and applies the sealed changes. **Idempotence** runs the play again. The first run commits and reloads once. The second reports `changed=0` with no commit or reload. |
| [`verify.yml`](../../../ansible/molecule/openwrt/verify.yml) | **Verify** checks converged UCI and DNS. It exercises plan refusal, verified restoration, and unverified recovery. The final case removes the owned guest after commit and reload to check actual transport loss. |
| [`destroy.yml`](../../../ansible/molecule/openwrt/destroy.yml) | **Destroy** checks the exact recorded ID and removes it only if ownership matches. A runtime error does not prove absence. |

Phase playbooks include these task files. They are not separate entry points.

| Task files | Consumer and purpose |
| --- | --- |
| [`preflight.yml`](../../../ansible/molecule/openwrt/tasks/preflight.yml), [`oci.yml`](../../../ansible/molecule/openwrt/tasks/oci.yml) | Create checks the nonroot account, private paths, and local Podman store. It checks mounts, namespaces, and capabilities before starting the guest. |
| [`receipt.yml`](../../../ansible/molecule/openwrt/tasks/receipt.yml), [`ownership.yml`](../../../ansible/molecule/openwrt/tasks/ownership.yml), [`register.yml`](../../../ansible/molecule/openwrt/tasks/register.yml) | The phases read the private receipt, check the exact ID, label, and image, and register the sole guest in memory. |
| [`remove.yml`](../../../ansible/molecule/openwrt/tasks/remove.yml) | Destroy and failed create remove only the verified ID and check its absence. |
| [`seed.yml`](../../../ansible/molecule/openwrt/tasks/seed.yml), [`read_native.yml`](../../../ansible/molecule/openwrt/tasks/read_native.yml), [`dns.yml`](../../../ansible/molecule/openwrt/tasks/dns.yml) | Prepare, apply, and verification load the seed when needed, read native state, and check DNS answers over loopback. |
| [`plan.yml`](../../../ansible/molecule/openwrt/tasks/plan.yml), [`guard.yml`](../../../ansible/molecule/openwrt/tasks/guard.yml), [`apply.yml`](../../../ansible/molecule/openwrt/tasks/apply.yml), [`recover.yml`](../../../ansible/molecule/openwrt/tasks/recover.yml) | Convergence and verification plan and seal the typed changes, check the seal before apply, and classify recovery if apply fails. |
| [`prove_recovery.yml`](../../../ansible/molecule/openwrt/tasks/prove_recovery.yml), [`prove_guard.yml`](../../../ansible/molecule/openwrt/tasks/prove_guard.yml), [`prove_conflict.yml`](../../../ansible/molecule/openwrt/tasks/prove_conflict.yml), [`prove_failed_apply.yml`](../../../ansible/molecule/openwrt/tasks/prove_failed_apply.yml), [`prove_unreachable.yml`](../../../ansible/molecule/openwrt/tasks/prove_unreachable.yml) | Verify runs the negative cases: stale and tampered plans, planner conflicts, post-commit restoration, missing preimage, and lost transport. |

## QEMU scenario files

The QEMU scenario lives in
[`ansible/molecule/openwrt_qemu/`](../../../ansible/molecule/openwrt_qemu/).
It mirrors the Podman scenario's lifecycle: preflight, image, launch,
console bootstrap, SSH pinning, registration, and owned removal.

| File | Consumer and purpose |
| --- | --- |
| [`molecule.yml`](../../../ansible/molecule/openwrt_qemu/molecule.yml) | `molecule test --scenario-name openwrt_qemu` reads the phase sequence: create, converge, idempotence, verify, destroy. |
| [`vars/main.yml`](../../../ansible/molecule/openwrt_qemu/vars/main.yml) | Phase playbooks load the scratch paths, image pin, release, and the synthetic desired state. |
| [`qemu-image.json`](image.json) is consumed from this directory | The create phase verifies the cached pinned image against the recorded file, size, and SHA-256. |
| [`create.yml`](../../../ansible/molecule/openwrt_qemu/create.yml) | **Create** preflights the host, prepares the owned disk, launches and bootstraps the guest, pins its host key, and proves the loopback-only boundary and native UCI read. A failed create removes the guest by its receipt only. |
| [`converge.yml`](../../../ansible/molecule/openwrt_qemu/converge.yml) | **Converge** runs the [openwrt_system role](../../../ansible/roles/openwrt_system/README.md) with the synthetic hostname and timezone plus the role's NTP defaults, then the [openwrt_firewall role](../../../ansible/roles/openwrt_firewall/README.md) and the [openwrt_wireless role](../../../ansible/roles/openwrt_wireless/README.md) against the staged fixtures. The wireless role runs with `openwrt_wireless_apply: false`, because this image carries no `wifi-scripts`. Then the [openwrt_network role](../../../ansible/roles/openwrt_network/README.md) converges over the seeded wan section; the LAN lifeline stays at its bootstrap values. **Idempotence** runs the same play again and requires `changed=0`. |
| [`verify.yml`](../../../ansible/molecule/openwrt_qemu/verify.yml) | **Verify** is an ordered list of six includes: it reads the applied settings, proves they survive a reboot, checks the static DHCP reservations by converging the [openwrt_dhcp role](../../../ansible/roles/openwrt_dhcp/README.md) inline, then checks what the firewall, wireless, and network roles wrote. |
| [`destroy.yml`](../../../ansible/molecule/openwrt_qemu/destroy.yml) | **Destroy** removes only the owned guest and checks the listener, disk, and key are gone. |

Phase playbooks include these task files. They are not separate entry points.

| Task file | Consumer and purpose |
| --- | --- |
| [`tasks/preflight.yml`](../../../ansible/molecule/openwrt_qemu/tasks/preflight.yml), [`tasks/image.yml`](../../../ansible/molecule/openwrt_qemu/tasks/image.yml) | Create checks the nonroot account, KVM, private paths, and the cached image, then prepares the per-run raw disk. |
| [`tasks/launch.yml`](../../../ansible/molecule/openwrt_qemu/tasks/launch.yml), [`tasks/receipt.yml`](../../../ansible/molecule/openwrt_qemu/tasks/receipt.yml) | Launch starts the one owned QEMU process and records the private receipt with its exact process identity, port, and disk. |
| [`tasks/bootstrap.yml`](../../../ansible/molecule/openwrt_qemu/tasks/bootstrap.yml), [`files/bootstrap_console.py`](../../../ansible/molecule/openwrt_qemu/files/bootstrap_console.py) | Bootstrap configures the guest over its serial console. Each command is a short, marker-checked shell line; the script fails closed on a partial marker. |
| [`tasks/register.yml`](../../../ansible/molecule/openwrt_qemu/tasks/register.yml), [`tasks/receipt.yml`](../../../ansible/molecule/openwrt_qemu/tasks/receipt.yml), [`tasks/ownership.yml`](../../../ansible/molecule/openwrt_qemu/tasks/ownership.yml) | Register binds the `lab-guest` host for every later play. It first reads this run's receipt and ties the recorded PID to the live process by exact command line. |
| [`tasks/remove.yml`](../../../ansible/molecule/openwrt_qemu/tasks/remove.yml) | Destroy and a failed create share this one cleanup path. It proves ownership before any signal, removes only that guest, and checks the process, port, disk, and key are gone. |
| [`tasks/verify/system.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/system.yml) | Verify reads the persisted hostname, timezone name, and timezone rule from UCI, plus the live kernel hostname and UTC offset, and requires each to match the desired state. |
| [`tasks/controller.yml`](../../../ansible/molecule/openwrt_qemu/tasks/controller.yml) | Every entry point includes this file to check the controller runs as a normal user, not as root. |
| [`tasks/seed_roles.yml`](../../../ansible/molecule/openwrt_qemu/tasks/seed_roles.yml), [`files/seed_firewall.conf`](../../../ansible/molecule/openwrt_qemu/files/seed_firewall.conf), [`files/seed_wireless.conf`](../../../ansible/molecule/openwrt_qemu/files/seed_wireless.conf) | Converge stages the firewall and wireless fixtures and seeds the synthetic wan section before the roles read them. Each carries a marker the role never writes (an unmanaged section, an unmanaged option value, the wan device value), so the idempotence rerun does not undo the first run's writes. The firewall fixture orders its zones away from the default and the wireless fixture names radios the role cannot deduce, exercising selection by `option name`. The pinned image ships no wan interface, so the lab seeds the section the network role manages that the image lacks. |
| [`tasks/verify/reboot.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/reboot.yml) | Verify snapshots the persisted values, reboots the guest, requires a new kernel boot ID, and requires the same persisted values after the reboot. |
| [`tasks/verify/dhcp.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/dhcp.yml), [`tasks/verify/dhcp_refusal.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/dhcp_refusal.yml) | Verify converges the [openwrt_dhcp role](../../../ansible/roles/openwrt_dhcp/README.md) inline against seeded reservations: the existing reservation is reused by its `option name`, a second run leaves no pending changes, and the refusal cases prove an ambiguous name and an identifier another reservation holds are both refused. |
| [`tasks/verify/firewall.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/firewall.yml), [`tasks/verify/wireless/wireless.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless.yml) | Verify reads the converged configuration back through UCI and compares it with the fixture: which section and option each write reaches, what the role preserves, which entries it skips, and which it refuses. |
| [`tasks/verify/firewall_refusal.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/firewall_refusal.yml) | The half every firewall refusal case shares: run the role, keep its refusal, require the committed file and the pending `uci changes firewall` to be unchanged, then restore the fixture and discard what the restore left pending. The ambiguous-zone, missing-zone and invalid-policy cases each supply their own disturbance and expected message. |
| [`tasks/verify/wireless/wireless_skip.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_skip.yml), [`tasks/verify/wireless/wireless_refusal.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_refusal.yml), [`tasks/verify/wireless/wireless_country.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_country.yml), [`tasks/verify/wireless/wireless_single.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_single.yml), [`tasks/verify/wireless/wireless_list_link.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_list_link.yml), [`tasks/verify/wireless/wireless_apply.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_apply.yml), [`tasks/verify/wireless/wireless_restore.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_restore.yml), [`tasks/verify/wireless/wireless_pending.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_pending.yml), [`tasks/verify/wireless/wireless_file_snapshot.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_file_snapshot.yml), [`tasks/verify/wireless/wireless_delta.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/wireless/wireless_delta.yml) | One file per wireless case block, each included by `tasks/verify/wireless/wireless.yml` and each restoring the fixture it disturbed: skips, entry refusals, the three country intentions, a single radio, a single-element link, and the refusal to apply where `/sbin/wifi` is absent. The last four are the shared helpers: they restore the fixture, require an empty pending delta before a run, fingerprint the committed file, and compare the exact change lines a run left. |
| [`tasks/verify/network.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/network.yml), [`tasks/verify/network_refusal.yml`](../../../ansible/molecule/openwrt_qemu/tasks/verify/network_refusal.yml) | Verify reads the LAN lifeline back at its bootstrap values, requires the converge delta on the seeded wan section and the globals ULA prefix, and requires the empty wan6 input to have skipped its write with nothing pending. The refusal loop runs the empty-address and null-netmask cases through the shared half: keep the refusal, require the committed file and the pending `uci changes network` unchanged. |
