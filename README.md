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

## Install

Review `mise.toml`, then run `mise install` from the repository root to install
the pinned Go and Task versions. The first install may need network access.

## Quickstart

After setup, run the checks without downloading tools or modules:

```sh
MISE_OFFLINE=1 mise exec -- task verify
```

This checks Go formatting, runs `go vet` and the unit tests, builds the
static binary, and validates `firmware/argon.json`. A successful validation
reports that the manifest matches the local contract.

To run just the candidate check:

```sh
MISE_OFFLINE=1 mise exec -- task firmware:validate
```

An installed `openwrt-ops` binary can also check a manifest directly with
`openwrt-ops validate firmware/argon.json`.

## Building the binary

Build a static, version-stamped binary without network access:

```sh
MISE_OFFLINE=1 mise exec -- task build:bin
```

This writes `build/openwrt-ops` stamped with the output of `git describe
--tags --always --dirty`, so `./build/openwrt-ops --version` reports the
built revision instead of the unstamped default `dev`. To install the CLI
into the Go bin directory, run `task build:install`; an installed binary
carries no stamp and reports `dev`.

## Auditing a native backup

The CLI also audits native OpenWrt configuration backups offline:

```sh
MISE_OFFLINE=1 mise exec -- go run ./cmd/openwrt-ops audit private/<name>.tar.gz
```

The audit inventories a `.tar.gz` from LuCI or `sysupgrade -b` without
extracting it, reporting file counts, DHCP sections, sensitive-member flags,
and anomalies. It never prints member contents. See the
[runbook](docs/runbooks/audit-openwrt-backup.md) for handling a real backup;
`task backup:audit` checks only the committed synthetic fixture.

## Status

The validator checks manifest structure and the first target's rules. It
doesn't confirm release or package availability, image compatibility, or
hardware behavior. It doesn't submit builds, flash devices, or contact a
router. The audit reports an archive's inventory locally; it doesn't
validate all UCI semantics or prove that a restore will work. See the
[roadmap](docs/roadmap.md) for work that still needs implementation or
qualification.
