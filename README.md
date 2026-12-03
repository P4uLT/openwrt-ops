# OpenWrt Ops

OpenWrt Ops is a local-first project for preparing firmware, auditing backups,
and planning recovery for upstream OpenWrt routers.

## Scope

- The firmware validator currently enforces the Raspberry Pi 4 candidate
  contract. It isn't a generic validator for other targets.
- The [RPi4 example](examples/rpi4/firmware-review.md) describes one firmware
  preparation scenario. Its package choices and storage layout aren't
  universal recommendations or hardware qualification.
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

## Documentation and example

To use the tool, start with the commands above, the
[backup audit runbook](docs/runbooks/audit-openwrt-backup.md), and the
[firmware review method](docs/firmware-review.md). These describe current
behavior, evidence requirements, and limits.

For a worked example, see the
[dated RPi4 firmware review](examples/rpi4/firmware-review.md). It applies
the method to the public manifest, with package availability and source
references. It isn't an installation guide or an operational log.

Real backups, local hardware findings, and deployment progress belong under
ignored `private/`, not in the public documentation or example.

## Status

The validator checks manifest structure and the first target's rules. It
doesn't confirm release or package availability, image compatibility, or
hardware behavior. It doesn't submit builds, flash devices, or contact a
router. The audit reports an archive's inventory locally; it doesn't
validate all UCI semantics or prove that a restore will work. See the
[roadmap](docs/roadmap.md) for work that still needs implementation or
qualification.
