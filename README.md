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

Review `mise.toml` and `go.mod`, then run these commands from the repository
root to install the pinned Go and Task versions and cache the Go modules:

```sh
mise install
mise exec -- go mod download
```

Both commands may need network access. Complete this setup before running
the offline checks; those checks refuse to download missing modules.

## Quickstart

After setup, run the checks without downloading tools or modules:

```sh
MISE_OFFLINE=1 mise exec -- task verify
```

This checks Go formatting, runs `go vet` and the unit tests, builds the
static binary, validates `firmware/argon.json`, and audits the committed
synthetic backup fixture. A successful validation reports that the manifest
matches the local contract; the fixture audit does not qualify a real backup.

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

After `task verify` or `task build:bin`, use the built CLI to audit a native
OpenWrt configuration backup offline:

```sh
./build/openwrt-ops audit private/BACKUP_NAME.tar.gz
```

Replace `BACKUP_NAME` with the name of your local backup.

The audit inventories a `.tar.gz` from LuCI or `sysupgrade -b` without
extracting it, reporting file counts, DHCP sections, sensitive-member flags,
and anomalies. It never prints member contents. See the
[runbook](docs/runbooks/audit-openwrt-backup.md) for handling a real backup;
`task backup:audit` checks only the committed synthetic fixture.

## Requesting and fetching an ASU image

Use this workflow for the public Raspberry Pi 4 manifest. Prerequisite:
build the CLI offline with `MISE_OFFLINE=1 mise exec -- task build:bin`.
Run each step separately. Use paths in a directory you control, such as
ignored `private/`. Do not send private configuration to the shared ASU
service: requests and builds may be publicly observable.

1. **Prepare offline.** Set `REVISION_CODE` to the expected revision of the
   target release. Set `REQUEST_FILE` to a new path in your local directory.

   ```sh
   ./build/openwrt-ops asu prepare firmware/argon.json \
     --version-code "$REVISION_CODE" -o "$REQUEST_FILE"
   ```

   The CLI saves the request, prints its SHA-256, and sends nothing. It does
   not look up or confirm the revision.

2. **Submit once, after approval.** Review the saved file and obtain
   explicit approval for its exact SHA-256. Set `APPROVED_SHA256` to that
   digest. The CLI checks the digest and sends those same bytes once.

   ```sh
   task asu:submit REQUEST="$REQUEST_FILE" SHA256="$APPROVED_SHA256"
   ```

   Save the printed `Build ID:` value. **If the outcome is unknown, stop.
   Do not resend.** The service may already have accepted the request;
   any later submission requires new explicit approval.

3. **Check the build.** For an approved status check, set `BUILD_ID` to
   the returned ID or to the ID of an existing build.

   ```sh
   task asu:status BUILD_ID="$BUILD_ID"
   ```

   If pending, check again manually later. If failed or not found, stop.

4. **Fetch the verified image.** When the build is complete and the
   download is approved, set `IMAGE_OUT` to a new path in your directory.

   ```sh
   task asu:fetch BUILD_ID="$BUILD_ID" OUT="$IMAGE_OUT"
   ```

   Fetch makes its own status check, so a separate status call is optional
   for a known build ID. Fetch refuses incomplete builds and never replaces
   an existing path. The service digest checks transfer integrity, not
   authenticity.

Neither `default` nor `verify` contacts ASU. See the
[ASU reference](docs/asu-build-service.md#cli-support) for command limits,
response meanings, and how the CLI verifies an image.

## Verifying an image offline

With the CLI built as above, check a downloaded image before any
installation. Only regular local gzip files containing a DOS/MBR image
with a SquashFS rootfs are supported:

```sh
./build/openwrt-ops image verify private/IMAGE_NAME.img.gz
```

Replace `IMAGE_NAME` with the name of your downloaded image.

The command accepts compressed files up to 1 GiB and expands the gzip stream
under the `--max-expand-mib` bound (default 1536 MiB). It checks gzip integrity,
the DOS/MBR partition table, and the SquashFS superblock at the rootfs partition.
If the expanded image is shorter than the declared partition end, that is
reported as padding, not corruption, provided the structural checks pass.
The printed minimum target size comes from the partition table.

Add `--sha256 EXPECTED_SHA256`, replacing `EXPECTED_SHA256` with the expected
64-digit hexadecimal digest of the compressed file. A match verifies
transfer integrity against that digest, not authenticity. Without the flag,
no comparison with an expected digest occurs. Nothing is mounted or written.
These checks do not prove boot, overlay, package contents, or device
compatibility.

## Documentation and example

To use the tool, start with the commands above, the
[backup audit runbook](docs/runbooks/audit-openwrt-backup.md), and the
[firmware review method](docs/firmware-review.md). These describe current
behavior, evidence requirements, and limits.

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
