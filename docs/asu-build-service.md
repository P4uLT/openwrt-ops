# Attended Sysupgrade (ASU) build service reference

This reference separates the upstream API, observations from one approved
build on 2026-12-03, and the CLI's supported behavior. For the operator
sequence, see [requesting and fetching an ASU image](../README.md#requesting-and-fetching-an-asu-image).

## Service and contract

The public service is <https://sysupgrade.openwrt.org>. Its machine-readable
contract is published as an OpenAPI 3.1.0 document at
<https://sysupgrade.openwrt.org/openapi.json>.

| Endpoint | Method | Purpose |
| --- | --- | --- |
| `/api/v1/build` | POST | Submit one build request. |
| `/api/v1/build/{request_hash}` | GET | Check the status of one submitted request. |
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
- In the observed build, a 180-second deadline interrupted the transfer
  about one third through. The service answered a later `Range` request
  with HTTP 200 and the full body, without `Content-Range`. A 200 response
  cannot be appended to a partial file. The CLI does not attempt resume.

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

See the [CLI reference](cli-reference.md#report-formats) for JSON reports.
`--output` names a new file, not a report destination; `-` is not accepted.

Only `asu submit`, `asu status`, and `asu fetch` contact ASU, and only on
explicit invocation. They use the fixed HTTPS service with no endpoint
override. The CLI does not follow redirects, retry, or poll. Metadata
requests have a 30-second budget through the response body; decoded
metadata bodies are limited to 8 MiB. Build IDs are 64 lowercase hex digits.

Use owner-controlled directories for local request files and output paths.
Keep real build evidence in [ignored local storage](firmware-review.md#keep-documentation-examples-and-local-evidence-separate).
Fetch assumes other users cannot replace the temporary file or its parent
directory during verification. The Task wrappers reserve the
`OPENWRT_OPS_TASK_` environment variable prefix for internal forwarding.
Leave those variables unset in the calling shell.

The offline gate tests the CLI with synthetic inputs and loopback HTTP
servers. The upstream observations above came from a separate approved
build, not from those tests. Neither verifies first boot or hardware.

### `asu prepare`

`asu prepare <manifest.json> --version-code <rev> [--filesystem <name>] [-o request.json]`

The command renders the request from a manifest that meets the
[firmware validation contract](firmware-review.md#cli-support). It prints
its endpoint and SHA-256 without contacting the service. It requires a
revision guard matching `[\w.,-]+` and accepts the listed filesystem
selectors, defaulting to `squashfs`. It never fetches the revision.
Without `-o`, it neither saves nor prints the body. With `-o`, it writes a
new file only. It adds `version_code` and `filesystem` to the seven public
manifest fields; it does not support custom repositories or first-boot
scripts.

### `asu submit`

`asu submit <request.json> --sha256 <approved-hex>`

The request must be a regular local file of at most 1 MiB. It must contain
one UTF-8 JSON object with unique keys and exactly the nine prepared fields.
The seven manifest fields must meet the same validation contract as
`asu prepare`. The two added fields must meet the preparation rules. Extra fields, including service-supported
`repositories` and `defaults`, are rejected.

Approval applies to the SHA-256 of the exact file bytes, not to equivalent
JSON. The required `--sha256` accepts upper- or lowercase hex. The CLI
validates the file and digest before sending those same bytes once as
`application/json` in a single POST. The CLI does not print the request.
The submitted request and build may be publicly observable.

| Result | Meaning |
| --- | --- |
| HTTP 202 with one valid `request_hash` | Accepted; the CLI prints the hash as `Build ID:` for `status` and `fetch`. |
| HTTP 400 or 422 | The service refused the request. |
| Other status, transport loss or cancellation after the attempt starts, or unreadable or invalid acceptance | Outcome unknown. The service may already have accepted the request. Stop; do not resend. Any later submission requires new explicit approval. |

### `asu status`

`asu status <build-id>` sends one GET to `/api/v1/build/<id>`.

| Response | CLI result |
| --- | --- |
| HTTP 202 | Pending. |
| HTTP 404 or 410 | Not found (possibly expired). |
| HTTP 200, `detail` and `imagebuilder_status` both `done` | Done if the request target and profile are present. |
| HTTP 200, both markers `failed` | Explicit build failure. |
| HTTP 200, both markers in `queued`, `pending`, `running`, `building` | Pending. |

Conflicting, missing, or unknown markers on HTTP 200 are rejected. For a
completed build the CLI prints the target, request profile, build directory,
and image summaries. It does not print build logs, echoed requests, or
raw response bodies. These rules describe the CLI, not all ASU versions.

### `asu fetch`

`asu fetch <build-id> -o <image.img.gz>` does one status lookup, then one
artifact GET if selection succeeds. The build must be complete, both
target fields must be `bcm27xx/bcm2711`, and the request profile must be
`rpi-4`. Exactly one image must match `filesystem: squashfs` and
`type: factory`. Ext4 and sysupgrade images are not matches.

`bin_dir` and `name` must each match `[A-Za-z0-9][A-Za-z0-9._-]*`.
The name must end in `.img.gz`, the declared size must be 1 byte to
256 MiB, and the SHA-256 must be 64 lowercase hex digits. The CLI builds
the store path from those segments and ignores response-supplied URLs.

The 20-minute artifact budget covers download and verification. The CLI
streams into a mode-0600 temporary file in the destination directory. It
requires the exact declared size and digest, at most 1536 MiB of expanded
data, and the offline image checks below with a 1024 MiB rootfs partition.
It checks for cancellation before publishing with a hard link. The link
creates the destination atomically without replacing an existing path,
even if that path appeared during transfer. If the filesystem cannot
create the link, the CLI fails instead of falling back. It removes the
temporary file after success or failure. There is no resume or fallback
transfer. The service digest checks integrity, not authenticity.

### `image verify`

`image verify [--sha256 <hex>] [--max-expand-mib <n>] <image.img.gz>`

The command reads a regular local gzip file up to 1 GiB. It checks bounded
gzip expansion and CRC integrity, ordered and non-overlapping DOS/MBR
partitions with no gaps between occupied slots, and exactly one type-`0x83`
rootfs partition. The SquashFS v4 superblock must declare data that fits in
the partition and the expanded image. The verifier does not support ext4
or other filesystem selectors. It reports a partition end beyond the
expanded image as padding if the structural checks pass.

`--max-expand-mib` defaults to 1536 MiB and accepts integers from 1 through
8796093022207. With `--sha256`, the CLI compares the compressed file's
SHA-256 to the supplied digest. Without it, there is no comparison with an
expected digest. Comparing the reported size with service metadata and
supplying the digest remain manual when using `image verify`.

## Sources

- OpenAPI contract: <https://sysupgrade.openwrt.org/openapi.json>
- ASU service: <https://sysupgrade.openwrt.org/>
- Filesystem selector prerequisite: OpenWrt PR #23425

The service observations above came from one approved build on 2026-12-03
for the `bcm27xx/bcm2711` `rpi-4` profile. The field definitions come from the
OpenAPI document retrieved that day. Revalidate before relying on them for
another release or profile.
