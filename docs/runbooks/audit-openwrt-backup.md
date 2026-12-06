# Audit a native OpenWrt backup

Inspect a native OpenWrt configuration backup locally, without extracting it
or contacting a router.

## Choose the input

Use the `.tar.gz` produced by OpenWrt's standard backup feature: export the
configuration in LuCI or create it with `sysupgrade -b`. A hand-built
tarball, a firmware image, or a custom rescue bundle is not a supported
input. A matching filename or a successful audit does not prove that
OpenWrt created the file; use a backup from a trusted source.

## Run the audit

1. Complete the local setup in the [README install section](../../README.md#install).
2. From the repository root, build the CLI offline:

   ```sh
   MISE_OFFLINE=1 mise exec -- task build:bin
   ```

3. Copy the native backup to `private/BACKUP_NAME.tar.gz`. Keep the original
   unchanged, restrict access to the copy, and confirm that Git ignores
   `private/`. Replace `BACKUP_NAME` with the name of your local backup.
4. From the repository root, run:

   ```sh
   ./build/openwrt-ops backup audit private/BACKUP_NAME.tar.gz
   ```

   Add `--format json` for machine-readable findings. See the
   [CLI reference](../cli-reference.md#report-formats) for the fields.

   The command reads tar members without extracting them. Output contains
   paths, counts, sizes, and flags, never member contents or symlink targets.

## Reading the result

Success reports regular-file and configuration-file counts, DHCP section
counts, path-only sensitive flags, symlink paths, and regular-file anomalies
outside `/etc`. Section counts come from lines starting with `config` and a
space or tab after leading whitespace is removed, not from a full UCI parser.
The audit never follows or extracts symlinks. Sensitive flags match a
fixed path policy, including Dropbear host keys, opkg keys, `rc.local`,
`uci-defaults` files, `etc/shadow`, and `etc/config/wireless`; they are not a
comprehensive secret scan. The audit does not validate all UCI semantics and
does not prove that a restore will work. If the audit fails, check the input
locally; do not unpack the archive wholesale or share its contents.

`task backup:audit` checks only the [audit test fixture](../../internal/backupaudit/testdata/synthetic-backup.tar.gz).
For a local walkthrough from audit through import, use the separate
[synthetic migration backup](migrate-openwrt-records.md#try-the-workflow-with-the-synthetic-backup).

## Input limits

The input must be a regular local file containing a well-formed gzip tar
archive. The audit rejects unsafe or duplicate member paths, hard links,
and member types other than regular files, directories, or symlinks.

| Limit | Maximum |
| --- | --- |
| Compressed archive | 128 MiB |
| Expanded archive, including headers and padding | 128 MiB |
| Archive members, including directory entries | 4096 |
| One regular file | 8 MiB |
| Combined regular-file contents | 64 MiB |

An archive that exceeds a limit is rejected, even if it is a native backup.
Audit failures return a nonzero exit status without exposing member contents.

## Next steps

- [Check the project scope](../../README.md#scope) before reusing a backup.
- After reviewing the audit, [import and plan selected DHCP/DNS records](migrate-openwrt-records.md).
  The audit itself does not select or import records.
