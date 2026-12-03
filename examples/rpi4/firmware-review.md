# Minimal Raspberry Pi 4 firmware example

This example keeps the native OpenWrt baseline and requests three packages:
LuCI HTTPS for web administration, Material to illustrate an alternative
theme, and btop for interactive monitoring. Material and btop are optional
example choices, not boot requirements or recommendations for every user.

The [firmware review method](../../docs/firmware-review.md) explains the
reusable checks. This page records one candidate's dated evidence, not an
installation guide or a qualified deployment.

| Example parameter | Value |
| --- | --- |
| Manifest | [firmware/argon.json](../../firmware/argon.json) |
| Release | OpenWrt 25.12.6 |
| Target and profile | `bcm27xx/bcm2711`, `rpi-4` |
| Requested layout | SquashFS, native writable overlay, 1024 MiB rootfs partition |
| Default-package handling | `diff_packages: false` |
| Evidence date | 2026-12-03 |

No ASU build, image installation, or hardware test was performed by this
review. It doesn't authorize those operations or production cutover.

## Native baseline and example choices

The [profile metadata][profiles] separates general `default_packages` from
`device_packages` for `rpi-4`. These are upstream components, not features
implemented by this repository:

| Capability | Declared default packages |
| --- | --- |
| Package management and trust | `apk-mbedtls`, `ca-bundle` |
| Configuration and network management | `uci`, `netifd` |
| DHCP and DNS | `dnsmasq` |
| Firewall | `firewall4`, `nftables` |
| IPv6 clients/services | `odhcp6c`, `odhcpd-ipv6only` |
| SSH access | `dropbear` |
| Filesystem support | `fstools`, `e2fsprogs`, `mkf2fs` |
| Profile network drivers | `kmod-usb-net-rtl8152`, `kmod-usb-net-lan78xx`, `kmod-r8169` |
| Profile I2C controller support | `kmod-i2c-bcm2835`, `kmod-i2c-brcmstb` |

The manifest doesn't repeat those packages. Under the
[ASU schema][asu-schema], `diff_packages: false` treats the explicit list as
additions and retains default packages. Omitting a default-package request
isn't a request to exclude that package from the image. Recheck defaults
when changing the release or profile.

### Web interface: published presence versus build intent

The [published build configuration][build-config] enables `luci`, `luci-ssl`,
and `luci-theme-bootstrap`; the [target-level package manifest][stock-manifest]
also lists them. Bootstrap is the existing theme in that published build,
not an additional theme selected here.

However, LuCI isn't explicitly listed in the profile metadata's default
package lists. A target-wide manifest isn't a per-profile ASU dependency
result. The example therefore requests `luci-ssl` explicitly to state its
web-administration intent, rather than assuming every custom build supplies
it. This isn't evidence that the package is absent from the published image
or that requesting it installs a second copy.

Per-profile ASU defaults weren't confirmed by this review. No build request
was sent. The final resolved package set remains to be verified from an
approved build response and artifact metadata.

### Three explicit requests

All three names appear in the feeds checked on 2026-12-03. None appears in
the declared profile defaults. This is request classification, not a claim
that all three are newly installed or that their dependencies were solved.

| Requested package | Published feed | Purpose in this example |
| --- | --- | --- |
| `luci-ssl` | [LuCI][feed-luci] | Explicit intent to include HTTPS web administration; already present in the published target build. |
| `luci-theme-material` | [LuCI][feed-luci] | Optional alternative theme to demonstrate a package addition. |
| `btop` | [Packages][feed-packages] | Optional interactive monitor, not a monitoring service or boot requirement. |

This is a minimal customization example, not the smallest possible bootable
OpenWrt image. It doesn't prescribe DNS filtering, metrics exporters, traffic
shaping, service discovery, storage utilities, or a personal shell/editor stack.

## Release and artifact evidence

| Check | Finding | Limit |
| --- | --- | --- |
| Release | 25.12.6 is the newest stable release listed in the inspected [release index][releases]. | Resolve the latest stable again before a later build, then pin its exact version. |
| Target | [Profile metadata][profiles] identifies `bcm27xx/bcm2711`, `rpi-4`, kernel `6.12.112`, and SquashFS factory/sysupgrade images. | Image availability doesn't prove a selected SSD boots or a WAN adapter works. |
| Packages | The three requested names exist in the cited feeds. | No dependency solve, conflict check, or runtime test was performed. |
| Rootfs size | The [ASU request schema][asu-schema] accepts integer `rootfs_size_mb` values from 1 through 1024. | The resulting partition size and overlay remain unverified. |
| Checksums | The target publishes [SHA-256 sums][sums] and a [PGP signature][sums-signature]. | This review hasn't authenticated the signing key or cryptographically verified the signature. |

The [25.12.6 notes][notes-current] date the release to 2026-10-18 and describe
security fixes in uhttpd, TLS libraries, and the kernel. An exact support-end
date wasn't established. The inspected notes contain no bcm27xx-specific
known-issue entry; this isn't a complete forum/issue-tracker survey or proof
of bug-free operation.

The [bcm27xx image recipe][image-recipe] passes
`CONFIG_TARGET_ROOTFS_PARTSIZE` to the image-generation script. Together
with the API size field, this supports requesting the intended size, not
claiming the produced image already has it.

The live schema also supports a `filesystem` selector, subject to target
ImageBuilder support. The local manifest doesn't currently set that field.
An approved future build must retain the explicit SquashFS artifact, response,
package metadata, and verification evidence. Inspect its partition table
and verify native overlay mounts during the isolated boot.

## Hardware and migration limits

| Concern | Published baseline | Evidence still needed |
| --- | --- | --- |
| USB/SSD boot | Raspberry Pi documents an [EEPROM bootloader][pi-eeprom] and [boot-order/USB mass-storage settings][pi-boot]. | Actual bootloader state and SSD/bridge boot compatibility; no EEPROM or boot-order changes are in scope. |
| Power | [Vendor guidance][pi-power] recommends a 3 A USB-C supply for Pi 4 and lists a 1.2 A USB peripheral limit. | Selected supply, cable, SSD bridge, and NIC behavior under load. |
| WAN | The profile declares network driver packages. | Exact adapter identity, supported bus/device, and interface mapping. Driver presence doesn't cover every adapter. |
| Cooling and shutdown | The profile declares I2C controller modules. | Board configuration, case/controller requirements, fan/shutdown implementation, and thermal qualification. Controller support isn't a complete cooling solution. |

No settings, scripts, package databases, or private-backup findings are inputs
to this public example. [OpenWrt 25.12 release notes][notes-initial] confirm
the transition to apk. A fresh image doesn't require converting the old opkg
package database; retained scripts or custom packages need review only if
selected for reuse. See the
[migration boundary](../../docs/firmware-review.md#separate-configuration-migration).

These limits prevent calling the example hardware-qualified or production-ready.
The method retains the
[production qualification boundary](../../docs/firmware-review.md#keep-production-qualification-separate).
A minimal package list doesn't waive those checks.

## Sources

Sources below were accessed on 2026-12-03. OpenWrt code links use the
`v25.12.6` tag. Raspberry Pi source links use documentation commit
`dca9d9cedacc285d6376b89a3079dfea04a304d2`; those describe vendor behavior,
not a verified installation state.

[releases]: https://downloads.openwrt.org/releases/
[profiles]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/profiles.json
[build-config]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/config.buildinfo
[stock-manifest]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/openwrt-25.12.6-bcm27xx-bcm2711.manifest
[feed-luci]: https://downloads.openwrt.org/releases/25.12.6/packages/aarch64_cortex-a72/luci/index.json
[feed-packages]: https://downloads.openwrt.org/releases/25.12.6/packages/aarch64_cortex-a72/packages/index.json
[asu-schema]: https://sysupgrade.openwrt.org/openapi.json
[sums]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/sha256sums
[sums-signature]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/sha256sums.asc
[notes-initial]: https://openwrt.org/releases/25.12/notes-25.12.0
[notes-current]: https://openwrt.org/releases/25.12/notes-25.12.6
[image-recipe]: https://github.com/openwrt/openwrt/blob/v25.12.6/target/linux/bcm27xx/image/Makefile
[pi-eeprom]: https://github.com/raspberrypi/documentation/blob/dca9d9cedacc285d6376b89a3079dfea04a304d2/documentation/asciidoc/computers/raspberry-pi/boot-eeprom.adoc
[pi-boot]: https://github.com/raspberrypi/documentation/blob/dca9d9cedacc285d6376b89a3079dfea04a304d2/documentation/asciidoc/computers/raspberry-pi/eeprom-bootloader.adoc
[pi-power]: https://github.com/raspberrypi/documentation/blob/dca9d9cedacc285d6376b89a3079dfea04a304d2/documentation/asciidoc/computers/raspberry-pi/power-supplies.adoc
