# Roadmap

The Go CLI validates the public Raspberry Pi 4 firmware candidate offline. It
has not submitted an ASU build, audited a backup, or qualified any hardware.
Complete each workstream with its own evidence; local tests do not qualify a
build or a device. Get separate approval for network requests and router contact.

## Native backup audit

**Next workstream:** Add a read-only local audit for native OpenWrt configuration
backups (`.tar.gz` exported by LuCI or `sysupgrade -b`). Keep real inputs under
ignored `private/`; use synthetic archives in tests. Read tar members in place,
reject unsafe paths and oversized inputs, and report findings without printing
raw configuration. Do not accept custom rescue bundles or restore anything.
Add the audit to the offline gate when it exists.

## Firmware and isolated installation

- [x] Add an offline validator for the first target's public manifest. The
  [README](../README.md#status) states what it does not prove.
- [ ] Review the release, package availability, WAN adapter driver, and hardware
  needs against upstream sources. Qualify replacement SSD, bridge, and power
  supply separately; do not stress-test the failing device.
- [ ] With approval, request a public ASU build. Verify and archive the explicit
  SquashFS artifact, checksum, package metadata, and response. Get separate
  approval before flashing.
- [ ] Boot the replacement SSD in isolation. Record the 1024 MiB rootfs
  partition, SquashFS and native overlay mounts, interface mapping, and console
  access. Verify the SSH host key out of band before approved SSH contact.

## Runtime configuration and migration

- [ ] Audit and pin vendor Ansible collections. Verify two independent SOPS/age
  identities with a synthetic canary; keep the real inventory encrypted or
  local and ignored. Require explicit host selection and approval for contact.
- [ ] Import selected settings only from a reviewed native OpenWrt backup.
  Test unknown UCI options, unsafe archive paths, and synthetic DHCP records.
- [ ] Validate the entire desired state before apply. Detect collisions,
  manage only owned named UCI sections, preserve unmanaged data, and reconcile
  deletions explicitly. Prove a second run has no changes on an isolated device.
- [ ] Qualify DHCP, DNS, IPv6, routing, and firewall behavior in isolation
  before an approved cutover.

## Cooling, monitoring, and recovery

- [ ] Resolve the fan and shutdown requirements against pinned upstream source.
  Qualify cooling and shutdown on the replacement device before production.
- [ ] Restrict metrics and health checks to the management network and retain
  history off-device.
- [ ] With approved, pinned SSH access, pull and validate a native backup before
  recording success. Prove encrypted off-device storage and an independent
  restore on a physically substituted medium; measure recovery time.
- [ ] Add scheduling, retention, and freshness alerts only after backup and
  restore have been proven.

## Upgrade and tooling

- [ ] Qualify one approved manual OWUT upgrade after backup and recovery work.
  Preserve filesystem and partition layout; compare offsets, overlay, and
  service state before and after.
- [ ] Add ASU artifact download or another hardware target only with its own
  tests and qualification. Do not automate firmware installation.
