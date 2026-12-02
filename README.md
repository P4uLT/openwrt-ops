# OpenWrt Ops

OpenWrt Ops is a local-first project for preparing firmware, auditing backups,
and planning recovery for upstream OpenWrt routers.

## Scope

- The Raspberry Pi 4 is the first hardware target. Other devices aren't qualified
  by this project.
- The first deployment targets one OpenWrt installation on a 250 GB SSD, with
  SquashFS, a native writable overlay, and a 1024 MiB rootfs partition.
- Dual boot, A/B partitions, EEPROM or boot-order changes, and self-hosted
  Attended Sysupgrade are out of scope.
- For backup audit and migration, the only supported input format is the native
  OpenWrt configuration backup. Custom recovery tools and deployment details
  stay outside Git.

## Status

This foundation contains project conventions and privacy rules. It doesn't
install tools, build or flash firmware, audit backups, or contact a router.
