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

## Preparing an ASU request

With the CLI built as above, prepare and save the exact Attended Sysupgrade
build request for the public manifest without sending it:

```sh
mkdir -p private
./build/openwrt-ops asu prepare firmware/argon.json \
  --version-code REVISION_CODE -o private/asu-request.json
```

Replace `REVISION_CODE` with the revision of the release being targeted;
a mismatch makes a later service build fail rather than producing another
revision. Preparation alone does not check the revision against the service.
`--version-code` is required: the CLI never fetches the current revision and
will not invent a guard. `--filesystem` selects the root filesystem (default
`squashfs`). The command prints the build endpoint, the SHA-256 of the exact
request bytes, and `Nothing was sent.` — it performs no network requests.
`-o` writes the body to a new file; an existing file is refused, never
overwritten. Without `-o`, the command prints only the endpoint and digest,
not the request body. Submitting the request requires separate approval;
the CLI does not automate it.

## Submitting one approved request

With the CLI built as above and after preparing a request offline, send
one approved build request in a single explicit POST:

```sh
./build/openwrt-ops asu submit private/asu-request.json --sha256 APPROVED_SHA256
```

Replace `private/asu-request.json` with your prepared request file and
`APPROVED_SHA256` with the exact SHA-256 you reviewed and approved. The
command validates that the file is a bounded regular local file in the
exact nine-field prepared form matching the supported RPi4 contract, and
that the digest of the bytes actually sent equals the approved digest,
before anything leaves the machine. It then sends those exact bytes once
against the public build service over HTTPS and prints the returned
build identifier. The service is shared: submitted requests and their
builds may be publicly observable. The command never retries or polls. If
the response is lost, the outcome is reported as unknown — the service
may still have accepted the request; resending needs a new explicit
approval. Save the printed build identifier: it is the `BUILD_ID` used by
`asu status` and `asu fetch`.

A complete operator chain looks like this. Run each step separately and
replace the shell variables with your local paths and values:

```sh
# 1. Prepare the request offline and review it:
./build/openwrt-ops asu prepare firmware/argon.json \
  --version-code "$REVISION_CODE" -o "$REQUEST_FILE"
# 2. Approve the exact SHA-256, then submit once and save the build ID:
task asu:submit REQUEST="$REQUEST_FILE" SHA256="$APPROVED_SHA256"
# 3. Check the build; if pending, look again manually later:
task asu:status BUILD_ID="$BUILD_ID"
# 4. When complete, fetch and verify into a new output path:
task asu:fetch BUILD_ID="$BUILD_ID" OUT="$IMAGE_OUT"
```

Only an explicitly invoked network task sends anything; `default` and
`verify` never do. There is no combined submit-and-wait task.

## Checking an ASU build

With the CLI built as above, check a submitted build by its identifier:

```sh
./build/openwrt-ops asu status BUILD_ID
```

Replace `BUILD_ID` with the 64-digit hex build identifier the service
returned. The command performs exactly one GET against the public build
service over HTTPS and prints the projected state and image summaries:
`done`, `pending`, an explicit build failure, or not found (possibly
expired). It never prints build logs, echoed requests, or raw response
bodies, and never polls. A pending build is checked again manually. The
build may be publicly observable on the shared service. Submitting a
request remains a separate, explicit step the CLI does not automate.

## Fetching a verified image

With the CLI built as above, download and verify the image of a completed
build to a new output path:

```sh
./build/openwrt-ops asu fetch BUILD_ID -o private/IMAGE_NAME.img.gz
```

Replace `BUILD_ID` with the build identifier and `IMAGE_NAME` with your
chosen output name. The command makes its own single status lookup, then
downloads the one SquashFS factory image of the completed build for the
supported Raspberry Pi 4 target from the public service over HTTPS. It
checks the declared compressed size, the service SHA-256, the MBR
partition table, and the 1024 MiB SquashFS rootfs layout before
publishing the file atomically. An existing output path is never
replaced; a canceled transfer never publishes. Comparing the digest
proves transfer integrity, not authenticity. Incomplete builds are
refused; if the build is pending, check again later with `asu status`.
There is no retry, resume, or fallback download. Submitting a request
remains a separate, explicit step the CLI does not automate.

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

The [ASU build service reference](docs/asu-build-service.md) records the
upstream build contract and image-verification methods verified on 2026-12-03.
The CLI implements the parts of that workflow verified so far — request
preparation, single-build status lookup, and image verification — and does
not submit builds or download images.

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
