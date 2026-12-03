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
| `rootfs_size_mb` | integer 1–1024, optional | Root filesystem partition size request. A request value is not proof of produced geometry; verify the image. |
| `filesystem` | enum, optional | One of `squashfs`, `ext4`, `ubifs`, `erofs`, `jffs2`, `jffs2-nand`, `targz`, `cpiogz`. The schema notes the selector needs ImageBuilder support (OpenWrt PR #23425). |
| `defaults` | string up to 40960 bytes, optional | First-boot script; the schema marks the feature as possibly dropped. |
| `repositories`, `repository_keys`, `repositories_mode` | optional | Additional package repositories and their trust. |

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

Operational rules the lifecycle implies:

- Submit once, then poll. Do not resubmit to "retry"; a 202 already accepted
  the request. Treat an ambiguous transport result as unknown and inspect the
  saved response before any further request.
- The request may be publicly observable on the shared service. Send only
  fields you intend to publish; never include private configuration.

## Select the artifact explicitly

In the verified 2026-12-03 build, `filesystem: "squashfs"` was echoed and
forwarded to the ImageBuilder (`ROOTFS_FILESYSTEM=squashfs` in `build_cmd`),
but the service reported and generated both SquashFS and ext4 images. A
filesystem selector is therefore a build preference, not a filter of the
result. When consuming the response:

- Select exactly one image by both `filesystem` and `type`. Never take the
  first entry of `images`.
- Do not assume the selector removed other variants; record which artifact
  you keep and why.

## Artifact integrity and limits

- `sha256` in the response is reported by the same service that produced the
  image. Matching it verifies the transfer, not authenticity. The verified
  custom build provided no signature; only stock release images publish
  signed checksums. Do not use stock-image checksums for a custom build.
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
   image stores the partition table with padding: the stored file can be
   much shorter than the declared partition end. In the verified image the
   table declared 1096 MiB while the file was 79 MiB. That is not corruption;
   the write target must still be at least the declared minimum.

These checks prove structure and transfer integrity. They do not prove boot
behavior, overlay function, package correctness inside the image, or device
compatibility. Installation and first boot need their own approval and
verification; this repository does not automate them.

## CLI support

The `openwrt-ops` CLI implements the offline parts of this workflow. It does
not submit builds, poll the service, download images, or flash devices.

- `asu prepare <manifest.json> --version-code <rev> [--filesystem <name>] [-o request.json]`
  renders the exact request body from a validated public manifest, prints
  the build endpoint and the SHA-256 of the request bytes, and sends
  nothing. The revision guard is required input; the CLI will not fetch
  one. `--filesystem` defaults to `squashfs`. `-o` writes the body to a
  new file only and refuses to overwrite.
- `image verify [--sha256 <hex>] [--max-expand-mib <n>] <image.img.gz>`
  implements the structural checks on a regular local file: bounded gzip
  expansion with a CRC check, DOS/MBR parsing, and the SquashFS superblock
  at the rootfs partition. It optionally compares the SHA-256 of the stored
  gzip bytes against `--sha256`. Comparing the reported size against the
  service response and supplying its SHA-256 with `--sha256` remain manual
  steps. `--max-expand-mib` defaults to 1536 MiB; non-positive values are
  rejected. A partition end beyond the stored file is reported as padding,
  not corruption.

Network operations — submit, status, download — remain unimplemented and
need their own approval, specification, and verification.

## Sources

- OpenAPI contract: <https://sysupgrade.openwrt.org/openapi.json>
- ASU service: <https://sysupgrade.openwrt.org/>
- Filesystem selector prerequisite: OpenWrt PR #23425

All service behavior above was verified against the live service on
2026-12-03 with one approved build for the `bcm27xx/bcm2711` `rpi-4` profile;
revalidate before relying on it for another release or profile.
