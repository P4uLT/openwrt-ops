# CLI reference

Run `openwrt-ops --help` for the command inventory, or
`openwrt-ops help DOMAIN COMMAND` for a leaf's syntax and example. Help does
not read inputs, write artifacts, or contact the network. For a positional
file path that begins with `-`, put `--` before the path and after the flags.
`--output FILE` (`-o FILE`) selects a new file, not a report format. ASU and
migration do not accept `-` as an output destination. Use a directory you
control for artifact files.

## Report formats

Report commands default to `--format text`. Use `--format json` for one JSON
object on stdout. The table lists the stable fields and their JSON types.
Report selection does not change validation, network calls, or what goes in
an artifact file.

| Command | JSON fields |
| --- | --- |
| `firmware validate` | `valid` (boolean, always `true` on success). This verdict covers the local contract, not package availability or hardware. |
| `backup audit` | `regular_files`, `dhcp_sections` (integers); `config_files` (array of objects with `name` string, `size` integer in bytes, and `sections` integer); `sensitive`, `anomalies`, `symlinks` (arrays of member names as strings). Counts and findings do not include member contents. Member names can still be sensitive. |
| `asu prepare` | `sha256` (string, 64 lowercase hexadecimal digits) of the exact request bytes. `--output` is optional and saves the request body to a file only. |
| `asu submit` | `build_id` (string, 64 lowercase hexadecimal digits). |
| `asu status` | Pending: `state` (string, `pending`) only. Done: `state` (string, `done`), `target`, `profile`, `bin_dir` (strings), and `images` (array of objects with `name`, `filesystem`, `type`, `sha256` as strings and `size` as an integer in bytes). The report contains no logs, echoed request, or raw response body. |
| `image verify`, `asu fetch` | `gzip_bytes`, `expanded_bytes`, `rootfs_index` (zero-based partition index), `rootfs_bytes`, `min_target_bytes`, `squashfs_major`, `squashfs_bytes_used` (integers), and `partition_end_beyond_image` (boolean). Fetch requires `--output`; the image is saved to that file, not stdout. |
| `migration plan` | `create`, `update`, `delete`, `unchanged` (integers). Optional `--output` saves the typed plan, which can contain private records. The stdout report contains counts only. |

`migration template` and `migration import` do not take `--format`. They
write only to the required `--output` file and are silent on success.
`asu submit`, `asu status`, and `asu fetch` contact the public ASU service;
[review the ASU boundaries](asu-build-service.md#cli-support) before using
these commands. All other leaves work offline.

## Migration artifacts

Use [the selection, import, and plan workflow](runbooks/migrate-openwrt-records.md)
to create artifacts offline. The `migration plan` stdout report contains
counts only. With `--output FILE`, the file also contains the version
(`version: 1`) and a `changes` array. Each change has an `op` and an `id`.

| Operation | Record values |
| --- | --- |
| `create` | `after` |
| `update` | `before` and `after` |
| `delete` | `before` |

The file can contain private record values. Keep artifacts from real inputs
under ignored `private/ansible/`. No migration command applies an artifact.
The [disposable lab](../examples/ansible/lab/README.md) generates its own
plan from synthetic inputs. It does not accept a saved operator plan.

## Exit codes and diagnostics

| Code | Meaning |
| --- | --- |
| `0` | Complete. A pending ASU build is a successful status check; plan differences and audit findings are successful reports. |
| `1` | Data, I/O, or service failure, or handled cancellation. Failed and not-found ASU builds also return `1`. |
| `2` | Command-line misuse. The diagnostic points to the relevant `--help`. |

On failure, canonical commands write a redacted diagnostic to stderr and no
result to stdout. A write failure can leave a partial report. An artifact
may already exist or a request may already have reached the service: an
output error does not undo the operation. If submission reports an unknown
outcome, stop. The service may have accepted the request. Do not resend
without new explicit approval. Shell statuses for unhandled signals are
outside these application exit codes.

## Compatibility

Use `firmware validate` and `backup audit` in new commands. The legacy
`validate` and `audit` entry points still work, without deprecation output.
Legacy `audit --json BACKUP` preserves its original stream contract: on an
archive failure it returns `1` and writes
`{"error":"cannot audit backup archive"}` to stdout, normally with no stderr.
Use `backup audit --format json BACKUP` for success-only JSON.
