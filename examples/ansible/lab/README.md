# Disposable OpenWrt labs

This directory documents two opt-in Molecule scenarios: the [QEMU lab](#run-the-qemu-lab)
and the frozen Podman [DHCP/DNS lab](#run-the-podman-lab).
Both accept no router, custom inventory, or real backup. The
[default controller checks](../../../ansible/README.md#check-tasks) need
neither Molecule nor a cached lab image.

- [Run guide](#prepare-a-rootless-linux-controller): how to prepare the
  controller and run each lab.
- [File reference](reference.md): every file each scenario consumes.
- [Boundaries and evidence](boundaries.md): what each guest proves, and
  what stays out of scope.

## Prepare a rootless Linux controller

Use a nonroot Linux/amd64 account with subordinate UID/GID ranges, user
namespaces, and a private `XDG_RUNTIME_DIR`. Use the same nonroot account
to provision and run both labs. Do not enable a Podman API socket, use
sudo, or grant access to a Docker daemon.

Complete [local tool setup](../../../README.md#install) first. From the
repository root, install the controller, lab collection, and pinned Molecule
dependency group. These setup commands may download dependencies:

```sh
mise exec -- task ansible:setup
mise exec -- task ansible:lab-galaxy
mise exec -- task ansible:lab-deps
```

## Run the QEMU lab

The QEMU scenario boots one official OpenWrt VM under KVM and tests the
[openwrt_system role](../../../ansible/roles/openwrt_system/README.md),
the [openwrt_firewall role](../../../ansible/roles/openwrt_firewall/README.md),
and the
[openwrt_wireless role](../../../ansible/roles/openwrt_wireless/README.md)
end to end: converge on synthetic fixtures, a second unchanged run,
verification of the applied settings, a guest reboot, and owned cleanup.
The system role is proved against the live kernel. The firewall and wireless
roles are proved against UCI contents only, and the wireless run stages its
writes because this image carries no `wifi-scripts`, so no reload ran. The
other tracked roles have no guest proof yet.

It needs no extra Galaxy collection, and additionally requires:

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

The gate lints the scenario and role before starting a guest. Read the
[task reference](../../../ansible/README.md#check-tasks) for the exact
recipes. If a boundary or ownership check fails, stop; do not broaden the
boundary. See the [boundaries page](boundaries.md) before reading a failed
run's cleanup behavior.

## Run the Podman lab

The Podman scenario is **frozen**: it keeps the existing DHCP/DNS parity
proof and no cutover is planned. New role work uses the QEMU lab above.

Prepare the same nonroot controller as the QEMU lab, plus native
`/usr/bin/podman` (the `podman` package on Arch). With approval to
retrieve the image, pull the [reviewed release digest](image.json) once.
Use default XDG config and data homes with no Podman connection or storage
overrides:

```sh
podman --remote=false pull --platform linux/amd64 \
  docker.io/openwrt/rootfs@sha256:14401c04218c2e0da0448f099710ada2460636a92395f353351cc616cf3f67af
```

Run the gate:

```sh
MISE_OFFLINE=1 mise exec -- task ansible:lab
```

If setup, image, isolation, or service checks fail, stop. Do not broaden
the boundary. If cleanup cannot prove ownership, retain the private receipt
under `ansible/.venv/openwrt.*/` for local inspection. Do not sweep by
name, tag, shared label, or image. Do not treat destroy as proof of
restoration.