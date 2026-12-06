# OpenWrt Ops

OpenWrt Ops is a local-first project for preparing firmware, auditing backups,
and planning recovery for upstream OpenWrt routers.

## Scope

- Firmware commands take explicit inputs. See the [firmware support limits](docs/firmware-review.md#cli-support) before choosing a target.
- Ansible checks use a synthetic inventory and temporary keys. There is no
  router apply task. The [opt-in lab](examples/ansible/lab/README.md) runs only
  against a disposable rootless OpenWrt guest.
- Dual boot, A/B partitions, EEPROM or boot-order changes, and self-hosted
  Attended Sysupgrade are out of scope.
- For backup audit and migration, the only supported input format is the native
  OpenWrt configuration backup. Custom recovery tools and deployment details
  stay outside Git.

## Install

Review `mise.toml`, `go.mod`, and the [Ansible controller pins](ansible/README.md).
From the repository root, install the pinned tools, cache the Go modules, and
set up the Ansible controller:

```sh
mise install
mise exec -- go mod download
mise exec -- task ansible:setup
```

Setup may download dependencies. The offline checks do not install them.

## Quickstart

After setup, run the checks without downloading tools or modules:

```sh
MISE_OFFLINE=1 mise exec -- task verify
```

This checks the [offline Ansible controller](ansible/README.md), checks Go
formatting, runs `go vet` and the Go unit tests, builds the static binary,
validates the public firmware example, and audits a synthetic backup. These
checks don't qualify a deployment or a real backup.

To check a manifest, set `MANIFEST_FILE` to its path and run:

```sh
MISE_OFFLINE=1 mise exec -- task firmware:validate MANIFEST="$MANIFEST_FILE"
```

The task has no default manifest. With an installed CLI, use
`openwrt-ops firmware validate -- "$MANIFEST_FILE"`.

Use the [CLI reference](docs/cli-reference.md) for report formats and exit codes.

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
./build/openwrt-ops backup audit private/BACKUP_NAME.tar.gz
```

Replace `BACKUP_NAME` with the name of your local backup.

The audit inventories a `.tar.gz` from LuCI or `sysupgrade -b` without
extracting it, reporting file counts, DHCP sections, sensitive-member flags,
and anomalies. It never prints member contents. See the
[runbook](docs/runbooks/audit-openwrt-backup.md) for handling a real backup;
`task backup:audit` checks only the committed synthetic fixture.

## Planning DHCP/DNS migration offline

Generate a selection template from a reviewed native backup, then import the
static DHCPv4 and local DNS records you choose. The template contains no
option values, such as `ip`, `mac`, or `name`. Write it to a protected path in
a directory you control. You can also author desired records directly.

- **Desired:** the records you want on the router.
- **Baseline:** the records the router has today, each marked `owned` true or false.

The plan prints a preview of owned changes. Use `--output` (`-o`) to name a
new file: required for template and import, optional for plan. Follow the
[migration runbook](docs/runbooks/migrate-openwrt-records.md) for supported
inputs and a synthetic walkthrough. These commands do not apply changes or
contact a router.

## Requesting and fetching an ASU image

Choose a manifest within the [current firmware support limits](docs/firmware-review.md#cli-support).
Set `MANIFEST_FILE` to its path. Build the CLI offline with
`MISE_OFFLINE=1 mise exec -- task build:bin`, then run each step separately.
Use paths in a directory you control. Do not send private configuration to
the shared ASU service: requests and builds may be publicly observable.

1. **Prepare offline.** Set `REVISION_CODE` to the expected revision of the
   target release. Set `REQUEST_FILE` to a new path in your local directory.

   ```sh
   ./build/openwrt-ops asu prepare "$MANIFEST_FILE" \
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

The [Raspberry Pi 4 worked example](examples/rpi4/firmware-review.md) shows
one public manifest, its package choices, and the evidence behind them. It
isn't an installation guide or an operational log.

Follow the [boundary for local evidence](docs/firmware-review.md#keep-documentation-examples-and-local-evidence-separate)
for real manifests, backups, and device findings. The repository skill
[`identity-separation`](.agents/skills/identity-separation/SKILL.md) applies
this boundary when changing tooling or docs.
