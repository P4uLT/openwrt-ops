# Attended Sysupgrade (ASU) build service reference

This page describes the upstream ASU HTTP service and the behavior verified
against it on 2026-12-03 with one approved build. It is reference material
for the service and the implemented offline CLI support. The `openwrt-ops`
CLI does not submit builds, download images, or flash devices.

## Service and contract

The public service is <https://sysupgrade.openwrt.org>. Its machine-readable
contract is published as an OpenAPI 3.1.0 document at
<https://sysupgrade.openwrt.org/openapi.json>.

| Endpoint | Method | Purpose |
| --- | --- | --- |
| `/api/v1/build` | POST | Submit one build request. |
| `/api/v1/build/{request_hash}` | GET | Poll the status of one submitted request. |
| `/store/{bin_dir}/{name}` | GET | Download one produced image artifact. |

The request body schema is `BuildRequest`. Required fields: `version`,
`target`, `profile`. Fields relevant to image selection:

| Field | Type and limit | Meaning |
| --- | --- | --- |
| `distro` | string, defaults to `openwrt` | Distribution selector. |
| `version` | string | Release version, for example `25.12.6`. |
| `version_code` | string, optional | Expected revision guard. The schema states that a differing revision makes the build fail rather than silently producing another revision. |
| `target` | string, `target/subtarget` | ImageBuilder target. |
| `profile` | string | Device profile, the ImageBuilder `PROFILE`. |
| `packages` | list of strings | Additions when `diff_packages` is false; the absolute set when true. |
| `diff_packages` | boolean, defaults to false | With true, packages outside the list are removed; the schema warns this can brick devices. Keep false to retain default packages. |
| `rootfs_size_mb` | integer 1–1024 or null, optional | Root filesystem partition size request. A request value is not proof of produced geometry; verify the image. |
| `filesystem` | enum or null, optional | One of `squashfs`, `ext4`, `ubifs`, `erofs`, `jffs2`, `jffs2-nand`, `targz`, `cpiogz`. The schema notes the selector needs ImageBuilder support (OpenWrt PR #23425). |
| `defaults` | string or null, optional; `maxLength: 40960` | First-boot script. The schema description also states a 40960-byte input-file limit and warns the feature might be dropped. |
| `repositories` | object mapping names to HTTP(S) URLs, optional; defaults to `{}` | Additional package repositories. |
| `repository_keys` | list of strings, optional; defaults to `[]` | Verification keys for those repositories. |
| `repositories_mode` | `append` or `replace`, optional; defaults to `replace` | Used when `repositories` is non-empty. `append` merges repositories; `replace` replaces the ImageBuilder repositories entirely. |

## Observed request lifecycle

Verified 2026-12-03 with one approved request; treat as observed behavior,
not a guaranteed contract.

1. A valid POST returns HTTP 202 with a JSON body containing `status`,
   `detail` (`queued`), `queue_position`, `enqueued_at`, and `request_hash`.
2. GET `/api/v1/build/{request_hash}` returns HTTP 200 once finished, with
   `detail` and `imagebuilder_status` set to `done`. The body echoes the
   request, includes the ImageBuilder `build_cmd`, resolved package
   `manifest`, `stdout`/`stderr`, and an `images` array.
3. Each `images` entry has `name`, `filesystem`, `type` (`factory` or
   `sysupgrade`), `size`, and `sha256`. The response also provides
   `bin_dir`; artifacts are stored at `/store/{bin_dir}/{name}`.

Before submission, obtain explicit approval for the exact request and its
status checks. The request may be publicly observable on the shared service.
Send only fields you intend to publish; never include private configuration.

For an approved submission:

- Submit once, then poll. Do not resubmit to "retry"; a 202 already accepted
  the request. Treat an ambiguous transport result as unknown and inspect the
  saved response before any further request.

## Select the artifact explicitly

In the verified 2026-12-03 build, `filesystem: "squashfs"` was echoed and
forwarded to the ImageBuilder (`ROOTFS_FILESYSTEM=squashfs` in `build_cmd`),
but the service reported and generated both SquashFS and ext4 images. The
selector did not exclude other variants in that observation; exclusivity
is not established for other builds. When consuming the response:

- Select exactly one image by both `filesystem` and `type`. Never take the
  first entry of `images`.
- Do not assume the selector removed other variants; record which artifact
  you keep and why.

## Artifact integrity and limits

- `sha256` in the response is reported by the same service that produced the
  image. Matching it verifies the transfer, not authenticity. The verified
  custom build provided no signature; stock release images publish signed
  checksums. Do not use stock-image checksums for a custom build.
- Downloads from the service can be slow. Budget a total time limit larger
  than the transfer, and persist progress and response headers during the
  transfer, not only at completion. In the verified session a 180-second
  budget truncated a transfer at about one third of the file.
- A `Range` resume can be answered with HTTP 200 and the full body, without
  `Content-Range` (observed 2026-12-03). Never append a 200 body to a partial
  file. Either restart the full download or stop for an explicit decision.

## Verify an image offline before any installation

Method verified 2026-12-03 on the downloaded SquashFS factory image, using
only local regular files; no mounting or device writes:

1. Check the downloaded size and SHA-256 against the service-reported values.
2. Decompress with the native `gzip` and a bounded output size; check the
   exit status.
3. Inspect the partition table read-only, for example `sfdisk --json` or
   `fdisk --list`. Expect a DOS/MBR table; for the verified `rpi-4` image:
   boot partition 64 MiB type `c`, rootfs partition 1024 MiB type `83`.
4. Read the filesystem superblock at the rootfs partition offset. SquashFS
   images start with magic `hsqs` (0x73717368), major version 4.
5. Record the minimum target size from the partition table. A SquashFS
   disk image can be shorter than its declared partition end. In the
   verified image the table declared 1096 MiB while the expanded image was
   about 79 MiB. That padding is not corruption; the write target must still
   be at least the declared minimum.

These checks verify structure and transfer integrity against the service
digest. They do not prove boot behavior, overlay function, package correctness
inside the image, or device compatibility. Installation and first boot need
their own approval and verification; this repository does not automate them.

## CLI support

The `openwrt-ops` CLI implements request preparation, one-shot build
submission, single build status lookup, verified image download, and
offline image verification. It does not flash devices.

- `asu prepare <manifest.json> --version-code <rev> [--filesystem <name>] [-o request.json]`
  renders the exact request body from a validated public manifest, prints
  the build endpoint and the SHA-256 of the request bytes, and sends
  nothing. The revision guard is required input; the CLI will not fetch
  one. `--filesystem` defaults to `squashfs`. `-o` writes the body to a
  new file only and refuses to overwrite. Without `-o`, the body is not
  printed or saved. The manifest must match the repository's RPi4 contract;
  the CLI adds `version_code` and `filesystem` but does not support the
  service's custom repositories or first-boot script fields.
- `image verify [--sha256 <hex>] [--max-expand-mib <n>] <image.img.gz>`
  accepts a regular local gzip file up to 1 GiB. It checks bounded gzip
  expansion with a CRC check, ordered and non-overlapping DOS/MBR partitions
  with no empty slots between table entries, exactly one type-`0x83` rootfs
  partition, and a SquashFS v4 superblock whose declared data fits in the
  partition and expanded image. It does not verify ext4 or the other
  filesystem selectors accepted by `asu prepare`. It optionally compares
  the SHA-256 of the stored
  gzip bytes against `--sha256`. Comparing the reported size against the
  service response and supplying its SHA-256 with `--sha256` remain manual
  steps. Without `--sha256`, no comparison with an expected digest occurs.
  `--max-expand-mib` defaults to 1536 MiB and accepts integers from 1 through
  8796093022207; values outside that range are rejected. A partition end
  beyond the expanded image is reported as padding, not corruption, if the
  structural checks pass.

- `asu status <build-id>` performs exactly one GET against
  `/api/v1/build/<id>` on the public service, using the fixed HTTPS
  origin with no endpoint override. It reports the projected state and
  image summaries: `done`, `pending`, an explicit build failure, or
  not found (possibly expired). A 202 response is reported as pending;
  HTTP 404/410 as not found; a 200 body with `detail` and
  `imagebuilder_status` both `done` is reported as done, with the echoed
  `target`, `request.target`, `request.profile`, `bin_dir`, and image
  entries (name, filesystem, type, size, SHA-256). Any other marker
  combination fails closed instead of being guessed. It never prints
  build logs, echoed requests, or raw response bodies, and never polls or
  retries. These state rules are the combinations this client supports,
  not a claim about every live ASU version. There is no status Taskfile
  automation for waiting: look again manually. The build may be publicly
  observable on the shared service.

- `asu fetch <build-id> -o <image.img.gz>` performs its own single
  status lookup plus one artifact download from the fixed public origin
  (no endpoint override, redirects refused). It requires a completed
  build whose top-level and request target are `bcm27xx/bcm2711` and
  whose request profile is `rpi-4`, and exactly one image entry with
  `filesystem` `squashfs` and `type` `factory`; decoy ext4 or sysupgrade
  entries never win, and duplicate matches are refused as ambiguous.
  `bin_dir` and `name` must each be one safe ASCII filename segment
  (no separators, traversal, dotfiles, or encoding tricks), the name
  must end in `.img.gz`, the declared size must be between 1 byte and
  256 MiB, and the digest a lowercase 64-digit hex SHA-256. The store
  path is built from those segments; response URLs are never used. The
  artifact is streamed into a mode-0600 temporary file in the
  destination directory under a 20-minute transfer budget that stays
  active through verification; short or surplus transfers are refused.
  The stored bytes must match the declared size and digest, expand
  within 1536 MiB, and hold an MBR with exactly the expected 1024 MiB
  type-`0x83` rootfs and a SquashFS v4 superblock. Publication is a
  hard link: atomic, create-if-absent, never replacing an existing
  path (including one created during the transfer), with the temporary
  file always removed. A filesystem that cannot hard-link fails
  explicitly. The digest proves transfer integrity, not authenticity.
  No retry, resume, or fallback occurs.

- `asu submit <request.json> --sha256 <approved-hex>` accepts one bounded
  regular local file up to 1 MiB. The file must be UTF-8 and a single
  JSON object with unique keys containing exactly the nine prepared
  fields; any other field — including the service-supported custom
  `repositories`, `defaults`, and first-boot script fields — is rejected.
  The seven manifest fields must satisfy the supported RPi4 contract,
  `version_code` the revision-guard pattern, and `filesystem` a
  supported selector. The approved `--sha256` is required and must match
  the SHA-256 of the exact bytes read from the file; those same bytes
  are then sent once as `application/json` in a single POST to
  `/api/v1/build` on the fixed public origin (no endpoint override,
  redirects refused, metadata-size limits on the response). Only an
  observed HTTP 202 carrying a valid 64-digit hex `request_hash` is an
  acceptance; that hash is printed as the build identifier. HTTP 400/422
  are definitive refusals. Anything else after the send — a lost
  connection, an unreadable or hash-less acceptance, a redirect, or an
  unexpected status — is reported as an unknown outcome: the service
  may have accepted the request. The command never retries, polls, or
  resends; a resend needs a new explicit approval. The service is
  shared: submitted requests and their builds may be publicly
  observable. The request is never printed or logged by the CLI.

Network operations are now submit, status, and fetch; all are explicit,
one-shot, and only run when the operator invokes them. Nothing is
automated on their behalf, and no task in the default verification
graph performs network I/O. Flashing and first boot remain outside the
CLI.

## Sources

- OpenAPI contract: <https://sysupgrade.openwrt.org/openapi.json>
- ASU service: <https://sysupgrade.openwrt.org/>
- Filesystem selector prerequisite: OpenWrt PR #23425

The service observations above came from one approved build on 2026-12-03
for the `bcm27xx/bcm2711` `rpi-4` profile. The field definitions come from the
OpenAPI document retrieved that day. Revalidate before relying on them for
another release or profile.
