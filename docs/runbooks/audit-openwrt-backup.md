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
2. Copy the native backup to `private/<name>.tar.gz`. Keep the original
   unchanged, restrict access to the copy, and confirm that Git ignores
   `private/`.
3. From the repository root, run:

   ```sh
   MISE_OFFLINE=1 mise exec -- env GOENV=off GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none GOSUMDB=off GOFLAGS=-mod=readonly go run ./cmd/openwrt-ops audit private/<name>.tar.gz
   ```

   Add `--json` before the path for a machine-readable findings document.
   The command reads tar members in place and prints paths, counts, and
   flags only.

## Reading the result

Success reports regular-file and configuration-file counts, DHCP section
counts, path-only sensitive flags, symlink paths, and anomalies outside
`/etc`. The audit never follows or extracts symlinks. Sensitive flags match a
fixed path policy, including Dropbear host keys, opkg keys, `rc.local`,
`uci-defaults` files, `etc/shadow`, and `etc/config/wireless`; they are not a
comprehensive secret scan. The audit does not validate all UCI semantics and
does not prove that a restore will work. If the audit fails, check the input
locally; do not unpack the archive wholesale or share its contents.

`task backup:audit` checks only the committed synthetic fixture and is not
the command for a real backup.

## Next steps

- [Review project status](../../README.md#status) to see what the audit does
  not prove.
- [Review the migration boundary](../firmware-review.md#separate-configuration-migration)
  before selecting settings for reuse. The audit does not implement migration.
