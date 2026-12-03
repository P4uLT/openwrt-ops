# OpenWrt Ops

OpenWrt Ops is a local-first project for preparing firmware, auditing backups,
and planning recovery for upstream OpenWrt routers.

## Scope

- The firmware validator currently enforces the Raspberry Pi 4 candidate
  contract. It isn't a generic validator for other targets.
- The [minimal RPi4 example](examples/rpi4/firmware-review.md) keeps the
  native baseline and requests LuCI HTTPS, an optional alternative theme,
  and btop. These example choices aren't universal recommendations or
  hardware qualification.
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

## Preparing an ASU request

Render the exact Attended Sysupgrade build request for the public manifest
without sending it:

```sh
MISE_OFFLINE=1 mise exec -- go run ./cmd/openwrt-ops asu prepare \
  firmware/argon.json --version-code <revision-code>
```

Replace `<revision-code>` with the revision of the release being targeted;
a mismatch fails the build rather than producing another revision.
`--version-code` is required: the CLI never fetches the current revision and
will not invent a guard. `--filesystem` selects the root filesystem (default
`squashfs`). The command prints the build endpoint, the SHA-256 of the exact
request bytes, and `Nothing was sent.` — it performs no network requests.
Use `-o <path>` to write the body to a new file; an existing file is refused,
never overwritten. Submitting the request is a separate manual step the CLI
does not automate.

## Verifying an image offline

Check a downloaded image before any installation, on a regular local file:

```sh
MISE_OFFLINE=1 mise exec -- go run ./cmd/openwrt-ops image verify \
  private/<name>.img.gz
```

The command expands the gzip stream under the `--max-expand-mib` size bound
(default 1536 MiB), parses the DOS/MBR partition table, and checks the SquashFS
superblock at the rootfs partition.
A stored file shorter than the declared partition end is reported as padding,
not corruption; the printed minimum target size comes from the partition
table. Use `--sha256 <hex>` to compare against the stored file's bytes: a
match proves transfer integrity, not authenticity. Nothing is mounted or
written. These checks prove structure and transfer integrity only, not boot,
overlay, package contents, or device compatibility.

## Documentation and example

To use the tool, start with the commands above, the
[backup audit runbook](docs/runbooks/audit-openwrt-backup.md), and the
[firmware review method](docs/firmware-review.md). These describe current
behavior, evidence requirements, and limits.

The [ASU build service reference](docs/asu-build-service.md) records the
upstream build contract and image-verification methods verified on 2026-12-03.
The CLI implements the offline parts of that workflow — request preparation
and image verification — and does not submit builds or download images.

For a worked example, see the
[minimal RPi4 firmware review](examples/rpi4/firmware-review.md). The
[public manifest](firmware/argon.json) requests only `luci-ssl`,
`luci-theme-material`, and `btop`, retaining upstream defaults with
`diff_packages: false`. The theme and monitor illustrate optional additions;
they aren't required to boot. The review distinguishes published native
components from explicit requests. It isn't an installation guide or an
operational log.

Real backups, local hardware findings, and deployment progress belong under
ignored `private/`, not in the public documentation or example.

## Status

The validator checks manifest structure and the first target's rules. It
doesn't confirm release or package availability, image compatibility, or
hardware behavior. It doesn't submit builds, flash devices, or contact a
router. The audit reports an archive's inventory locally; it doesn't
validate all UCI semantics or prove that a restore will work.
