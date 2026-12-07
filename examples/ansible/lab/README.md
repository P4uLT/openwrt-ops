# Verify DHCP/DNS in a disposable OpenWrt lab

This directory documents two opt-in Molecule scenarios: the Podman
[DHCP/DNS lab](#run-the-offline-lab) and the [QEMU system-basics
lab](#run-the-qemu-lab). Both accept no router, custom inventory, or real
backup. The [default controller checks](../../../ansible/README.md#check-tasks)
need neither Molecule nor a cached lab image.

## Prepare a rootless Linux controller

Use a nonroot Linux/amd64 account with native `/usr/bin/podman` (the `podman`
package on Arch), subordinate UID/GID ranges, user namespaces, and a private
`XDG_RUNTIME_DIR`. The lab checks the default rootless overlay graph and
run paths. Do not enable a Podman API socket, use sudo, or grant access to
a Docker daemon. Use the same nonroot account to provision and run the lab.

Complete [local tool setup](../../../README.md#install) first. From the
repository root, install the controller, lab collection, and pinned Molecule
dependency group. These setup tasks may download dependencies:

```sh
mise exec -- task ansible:setup
mise exec -- task ansible:lab-galaxy
mise exec -- task ansible:lab-deps
```

With approval to retrieve the image, pull the
[reviewed release digest](image.json) once. Use default XDG config and data
homes with no Podman connection or storage overrides:

```sh
podman --remote=false pull --platform linux/amd64 \
  docker.io/openwrt/rootfs@sha256:14401c04218c2e0da0448f099710ada2460636a92395f353351cc616cf3f67af
```

## Run the offline lab

```sh
MISE_OFFLINE=1 mise exec -- task ansible:lab
```

The gate builds the CLI offline and lints the scenario and role before
starting a guest. Read the [task reference](../../../ansible/README.md#check-tasks)
for the exact recipes. The checks do not install dependencies or pull images.

If setup, image, isolation, or service checks fail, stop. Do not broaden the
boundary. If cleanup cannot prove ownership, retain the private receipt
under `ansible/.venv/openwrt.*/` for local inspection. Do not sweep by name,
tag, shared label, or image. Do not treat destroy as proof of restoration.

## Lab inputs

| File | Consumer and purpose |
| --- | --- |
| [`image.json`](image.json) | `podman pull` uses the listed digest. The create phase reads the pin to check the cached release, platform, and image identity. |
| [`requirements.yml`](requirements.yml) | `ansible:lab-galaxy` installs the pinned Podman connection collection. |
| [`fixtures/seed.uci`](fixtures/seed.uci) | The prepare phase and recovery tests load this starting `dhcp` package. |
| [`fixtures/baseline.json`](fixtures/baseline.json) and [`fixtures/converged.json`](fixtures/converged.json) | `migration plan --baseline` uses the first file for the seed and the second for the converged state. Both record ownership. |
| [`fixtures/desired.json`](fixtures/desired.json) | `migration plan --desired` reads the requested records and explicit deletion. |
| [`fixtures/seed.show`](fixtures/seed.show) and [`fixtures/converged.show`](fixtures/converged.show) | The scenario checks native `uci show dhcp` against these expected outputs before planning and after apply. The checks include unmanaged sections and list order. |
| [`roles/openwrt_records/tasks/main.yml`](roles/openwrt_records/tasks/main.yml) and [`roles/openwrt_records/handlers/main.yml`](roles/openwrt_records/handlers/main.yml) | The apply step runs the fixture-only role. The tasks stage and commit typed UCI changes. The handler reloads dnsmasq after a changed commit. |

This README is the lab's run guide and file reference. No task reads it.

## Scenario files

`ansible:lab` runs the Ansible-native scenario with no Molecule runtime
driver. The files below live in [`ansible/molecule/openwrt/`](../../../ansible/molecule/openwrt/).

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

## Run the QEMU lab

The QEMU scenario boots one official OpenWrt VM under KVM and tests the
[system-basics role](../../../ansible/roles/openwrt_system_basics) end to
end: converge, a second unchanged run, verification of the applied settings,
a guest reboot, and owned cleanup.

Prepare the same nonroot controller and pinned tools as the Podman lab.
The QEMU scenario needs no extra Galaxy collection. It additionally requires:

- a readable and writable `/dev/kvm` (there is no TCG fallback), and
- `qemu-system-x86_64` on `PATH`.

Retrieve the pinned image separately with owner approval, place it in a
private directory, and export `QEMU_IMAGE_DIR`. The scenario never fetches
implicitly; a missing image fails with setup instructions. Verify the pinned
digest against the [image record](qemu-image.json) before use:

```sh
sha256sum "$QEMU_IMAGE_DIR/openwrt-25.12.6-x86-64-generic-squashfs-combined.img.gz"
```

Then run the gate from the repository root:

```sh
MISE_OFFLINE=1 QEMU_IMAGE_DIR="/path/to/private/qemu-manual" \
  mise exec -- task ansible:lab-qemu
```

The scenario files live in
[`ansible/molecule/openwrt_qemu/`](../../../ansible/molecule/openwrt_qemu/).
They mirror the Podman scenario's lifecycle: preflight, image, launch,
console bootstrap, SSH pinning, registration, and owned removal task files.
`tasks/console.yml` seeds the guest over its serial console through
`files/seed_console.py`; each command is a short, marker-checked shell line,
and the script fails closed on a partial marker. Serial is used only for
this one-shot bootstrap and the host-key read. All later traffic uses the
pinned SSH session.

## QEMU lab boundary and evidence

- One disposable VM per run: nonroot KVM, one per-run raw disk, one
  `user` netdev with `restrict=on,ipv6=off`, and a single
  `127.0.0.1` host forward. No bridged or public listener, no shared host
  files, no guest egress.
- SSH is pinned, not trusted on first use: the dropbear host key is read
  over the serial console before any connection, password and
  root-password authentication are disabled, and the ephemeral client key is
  the only credential. A per-run nonce file proves the session reaches this
  invocation's guest.
- Destroy proves ownership before it acts: the recorded process identity is
  compared against the live process before any signal, and the listener,
  disk, and key removals are checked before the receipt is forgotten.
- The guest deliberately deviates from `--network none`: QEMU user
  networking provides the loopback-forwarded SSH transport. `restrict=on`
  is enforced by QEMU, not by a guest configuration.

The scenario tests the pinned OpenWrt release and the system-basics role
contract. It does not prove NTP synchronization (the role only preserves or
stages explicit peers), full time-zone data (the image ships the POSIX
fallback only), DHCP/DNS parity, or any router or Pi qualification.

## Scope of the evidence

Podman runs locally with `--remote=false`, `--pull=never`, and `--network=none`.
It uses no daemon socket, host mounts, or shared host namespaces. The lab
trusts the host kernel, runtime, and reviewed local user configuration.

The only capability added to the rootless defaults is **NET_RAW**.
Without it, the pinned dnsmasq 2.93 binary refused startup. Its
[capability self-check][dnsmasq] requires NET_RAW with UBus enabled.
The service started without NET_ADMIN. [Pi-hole's container
guidance][pihole] also distinguishes capabilities by service requirements.
It does not define this lab's capability set. NET_RAW can act on the
guest's loopback, but cannot open raw sockets on host interfaces from this
private network namespace.

The stock OpenWrt 25.12.6 dnsmasq ujail cannot perform its namespace and
cgroup operations in this guest. At seed time the harness neutralizes only
the eight dnsmasq jail setup and mount calls. This follows the
[container image workaround][distrobuilder] discussed in [lxc-ci #586][issue].
The outer guest remains isolated. The convergence role never edits init
scripts. Do not copy the seed edit to a router.

The lab tests the pinned native userspace path and local DNS. It does not
qualify ujail confinement, DHCP leases, routing, firewall rules, hardware,
or production recovery.

[dnsmasq]: https://github.com/imp/dnsmasq/blob/master/src/dnsmasq.c
[pihole]: https://docs.pi-hole.net/docker/configuration/#note-on-capabilities
[distrobuilder]: https://github.com/lxc/lxc-ci/blob/a5ed954cf2c52e8148207df59321e8b02525ef75/images/openwrt.yaml#L477
[issue]: https://github.com/lxc/lxc-ci/issues/586
