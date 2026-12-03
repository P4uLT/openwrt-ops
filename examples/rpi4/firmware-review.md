# Raspberry Pi 4 firmware review example

This dated example applies the [firmware review method](../../docs/firmware-review.md)
to the repository's Raspberry Pi 4 candidate. It isn't a universal package
recommendation, installation guide, or record of a qualified deployment.
All 41 requested package names appear in the feeds checked for this release.

| Example parameter | Value |
| --- | --- |
| Manifest | [firmware/argon.json](../../firmware/argon.json) |
| Release | OpenWrt 25.12.6 |
| Target and profile | `bcm27xx/bcm2711`, `rpi-4` |
| Storage scenario | One installation on a 250 GB SSD |
| Requested layout | SquashFS, native writable overlay, 1024 MiB rootfs partition |
| Evidence date | 2026-12-03 |

These parameters describe this example, not defaults for other hardware.
No ASU build, image installation, or hardware test was performed by this
review. It doesn't authorize those operations or production cutover.

## Evidence and limits

Public sources were checked on 2026-12-03 against the
[candidate manifest](../../firmware/argon.json). Feed indexes and the live ASU
schema can change; these findings aren't a permanent availability guarantee.

| Check | Finding | What it doesn't prove |
| --- | --- | --- |
| Release | 25.12.6 is the newest stable release listed in the inspected [release index][releases]. | A future build must resolve the latest stable again and pin its exact version. |
| Target | Published [profile metadata][profiles] identifies `bcm27xx/bcm2711`, `rpi-4`, kernel `6.12.112`, and SquashFS factory/sysupgrade images. | A selected SSD boots or a WAN adapter works. |
| Packages | 41 of 41 names appear in the feeds below. | Dependency resolution, package conflicts, image size, or runtime compatibility. |
| Rootfs size | The [ASU request schema][asu-schema] accepts integer `rootfs_size_mb` values from 1 through 1024. | A produced image has a 1024 MiB partition and working native overlay. |
| Checksums | The target publishes [SHA-256 sums][sums] and a [PGP signature][sums-signature]. | This review hasn't authenticated the signing key or cryptographically verified the signature. |
| Hardware | Vendor documentation describes EEPROM boot configuration and power requirements. | The actual board, SSD bridge, supply, cooling, or shutdown behavior is qualified. |

## First isolated boot baseline

The manifest is unchanged by this review. Its package selection illustrates
one preparation scenario, not a minimal boot requirement.
[OpenWrt 25.12 release notes][notes-initial] confirm the move to apk and
describe custom images containing selected packages. This example starts
from a fresh image, not a converted opkg installation.

Package availability is enough to continue image preparation, not enough to
claim a successful build or boot. The later approved ASU request must retain
its response, package metadata, explicit SquashFS artifact, and verification
evidence. The [live schema][asu-schema] supports a `filesystem` selector,
subject to target ImageBuilder support. The local manifest doesn't currently
set that field; this review doesn't modify the request contract.

The [bcm27xx image recipe][image-recipe] passes
`CONFIG_TARGET_ROOTFS_PARTSIZE` to the image-generation script. Together
with the API size field, this supports requesting the intended size.
Neither source substitutes for inspecting the resulting partition table
and verifying SquashFS/native overlay mounts during the isolated boot.

### Native baseline and explicit requests

The [profile metadata][profiles] separates general `default_packages` from
`device_packages` for `rpi-4`. Examples of the existing baseline are:

| Capability | Declared default packages |
| --- | --- |
| Package management and trust | `apk-mbedtls`, `ca-bundle` |
| Configuration and network management | `uci`, `netifd` |
| DHCP and DNS | `dnsmasq` |
| Firewall | `firewall4`, `nftables` |
| IPv6 clients/services | `odhcp6c`, `odhcpd-ipv6only` |
| SSH access | `dropbear` |
| Filesystem support | `fstools`, `e2fsprogs`, `mkf2fs` |

These are upstream components, not functionality implemented by this project.
Their presence doesn't establish that a deployment's configuration is correct.

Four of the manifest's 41 names already occur in the profile's
`device_packages`:

- `kmod-usb-net-rtl8152`
- `kmod-usb-net-lan78xx`
- `kmod-r8169`
- `kmod-i2c-bcm2835`

The manifest sets `diff_packages: false`. Under the
[ASU schema][asu-schema], that treats the list as additions and retains the
default packages. These four explicit requests are redundant under that
contract; omitting a redundant request is different from excluding its
package from the image. No package is removed from the manifest by this review.
Recheck profile defaults if the release or profile changes.

The other 37 names are requests outside the declared defaults, not 37 proven
new installations. For example, the published
[target-level manifest][stock-manifest] also lists `luci`, `luci-ssl`,
`luci-app-attendedsysupgrade`, and `owut`. That target-wide list isn't a
per-profile ASU dependency result and doesn't explain why they were included.
Don't remove those requests on this evidence alone.

Dependency-derived packages need their own evidence. A native driver can pull
in another module, and a requested metapackage can pull in other requested
names. This review hasn't resolved those relationships; it doesn't classify
`kmod-i2c-core` or overlapping LuCI requests as removable dependencies.

### Requested package availability

Every row means **present by name**, checked on 2026-12-03. The classification
compares the request with `default_packages` and the `rpi-4` profile's
`device_packages` in the [profile metadata][profiles]. It isn't a resolved
installation delta or a reason to remove a dependency.

| Requested package | Published feed | Request classification |
| --- | --- | --- |
| `luci` | [LuCI][feed-luci] | Outside declared defaults. |
| `luci-ssl` | [LuCI][feed-luci] | Outside declared defaults. |
| `luci-app-attendedsysupgrade` | [LuCI][feed-luci] | Outside declared defaults. |
| `owut` | [Packages][feed-packages] | Outside declared defaults. |
| `openssh-sftp-server` | [Packages][feed-packages] | Outside declared defaults. |
| `adguardhome` | [Packages][feed-packages] | Outside declared defaults. |
| `kmod-usb-net-rtl8152` | [Kernel modules][feed-kmods] | Profile default; explicit duplicate. |
| `kmod-usb-net-lan78xx` | [Kernel modules][feed-kmods] | Profile default; explicit duplicate. |
| `kmod-usb-net-cdc-ether` | [Kernel modules][feed-kmods] | Outside declared defaults. |
| `kmod-usb-net-cdc-ncm` | [Kernel modules][feed-kmods] | Outside declared defaults. |
| `kmod-usb-net-rndis` | [Kernel modules][feed-kmods] | Outside declared defaults. |
| `kmod-r8169` | [Kernel modules][feed-kmods] | Profile default; explicit duplicate. |
| `i2c-tools` | [Packages][feed-packages] | Outside declared defaults. |
| `kmod-i2c-core` | [Kernel modules][feed-kmods] | Outside declared defaults. |
| `kmod-i2c-bcm2835` | [Kernel modules][feed-kmods] | Profile default; explicit duplicate. |
| `smartmontools` | [Packages][feed-packages] | Outside declared defaults. |
| `smartmontools-drivedb` | [Packages][feed-packages] | Outside declared defaults. |
| `usbutils` | [Packages][feed-packages] | Outside declared defaults. |
| `block-mount` | [Target packages][feed-target] | Outside declared defaults. |
| `prometheus-node-exporter-lua` | [Packages][feed-packages] | Outside declared defaults. |
| `prometheus-node-exporter-lua-hwmon` | [Packages][feed-packages] | Outside declared defaults. |
| `prometheus-node-exporter-lua-netstat` | [Packages][feed-packages] | Outside declared defaults. |
| `prometheus-node-exporter-lua-nat_traffic` | [Packages][feed-packages] | Outside declared defaults. |
| `prometheus-node-exporter-lua-openwrt` | [Packages][feed-packages] | Outside declared defaults. |
| `prometheus-node-exporter-lua-thermal` | [Packages][feed-packages] | Outside declared defaults. |
| `prometheus-node-exporter-lua-uci_dhcp_host` | [Packages][feed-packages] | Outside declared defaults. |
| `bind-dig` | [Packages][feed-packages] | Outside declared defaults. |
| `ethtool` | [Base][feed-base] | Outside declared defaults. |
| `iperf3` | [Packages][feed-packages] | Outside declared defaults. |
| `curl` | [Packages][feed-packages] | Outside declared defaults. |
| `tcpdump` | [Base][feed-base] | Outside declared defaults. |
| `luci-app-sqm` | [LuCI][feed-luci] | Outside declared defaults. |
| `luci-app-wol` | [LuCI][feed-luci] | Outside declared defaults. |
| `luci-theme-material` | [LuCI][feed-luci] | Outside declared defaults. |
| `avahi-dbus-daemon` | [Packages][feed-packages] | Outside declared defaults. |
| `zsh` | [Packages][feed-packages] | Outside declared defaults. |
| `vim` | [Packages][feed-packages] | Outside declared defaults. |
| `tmux` | [Packages][feed-packages] | Outside declared defaults. |
| `btop` | [Packages][feed-packages] | Outside declared defaults. |
| `htop` | [Packages][feed-packages] | Outside declared defaults. |
| `diffutils` | [Packages][feed-packages] | Outside declared defaults. |

The kernel-module feed is tied to `6.12.112` and its ABI identifier in the
profile metadata. A later image build must use its matching kernel and
module set, not mix this feed with another build.

### WAN driver coverage

The [USB module definitions][usb-modules] and
[network module definitions][net-modules] describe these driver families.
Actual adapter identity and interface mapping remain unverified.

| Driver | Described hardware or interface class | Verdict |
| --- | --- | --- |
| `kmod-usb-net-rtl8152` | Realtek RTL8152 USB-to-Ethernet family | Available; exact adapter match pending. |
| `kmod-usb-net-lan78xx` | Microchip LAN78XX USB Ethernet | Available; exact adapter match pending. |
| `kmod-usb-net-cdc-ether` | USB CDC Ethernet | Available; device class match pending. |
| `kmod-usb-net-cdc-ncm` | USB CDC NCM | Available; device class match pending. |
| `kmod-usb-net-rndis` | USB RNDIS | Available; device class match pending. |
| `kmod-r8169` | Realtek PCI Ethernet; definition requires `PCI_SUPPORT` | Available, but not a USB NIC driver; no removal justified by this review. |

These six entries don't establish support for every USB adapter. No driver
is removed without evidence about the hardware actually selected.

### Release security and errata

The [25.12.6 notes][notes-current] date the release to 2026-10-18 and describe
security fixes in uhttpd, TLS libraries, and the kernel. No newer stable
release appeared in the inspected index. An exact support-end date wasn't
established by this review.

The notes list a known SQM CAKE MQ throughput issue. Because `luci-app-sqm`
is requested, SQM behavior belongs in later performance qualification if
that configuration is selected. Package presence alone doesn't establish
that the affected mode is active.

The inspected release notes contain no bcm27xx-specific known-issue entry.
This isn't a complete forum/issue-tracker search or evidence of bug-free
operation.

### Hardware prerequisites still open

| Concern | Source-backed baseline | Remaining evidence |
| --- | --- | --- |
| USB/SSD boot | Raspberry Pi documents an [EEPROM bootloader][pi-eeprom] and [boot-order/USB mass-storage settings][pi-boot]. | Bootloader state and selected SSD/bridge boot compatibility; no EEPROM or boot-order changes are in scope. |
| Power | [Vendor guidance][pi-power] recommends a 3 A USB-C supply for Pi 4 and lists a 1.2 A USB peripheral limit. | Actual supply, cable, SSD bridge, and NIC behavior under load. |
| I2C and cooling | Both requested I2C kmods and `i2c-tools` exist in the checked feeds. | Board configuration, exact case/controller, pinned fan/shutdown implementation, and thermal qualification. Package presence isn't a fan-control implementation. |
| SMART | `smartmontools` and its drive database exist in the package feed. | USB bridge command pass-through and real-drive readings; availability doesn't prove SMART works through the selected bridge. |

These limits prevent calling this example hardware-qualified. They describe
evidence a deployment would need, not progress on a particular installation.

## Boundary of the example

No settings, scripts, package databases, or private-backup findings are inputs
to this public example. Selective configuration import and any adaptation of
retained opkg-dependent scripts are separate from fresh-image preparation;
see the [migration boundary](../../docs/firmware-review.md#separate-configuration-migration).

Package-list cleanup and additional tools can follow isolated testing.
No package is added or removed here. The method retains the
[production qualification boundary](../../docs/firmware-review.md#keep-production-qualification-separate);
this example doesn't establish production readiness.

## Sources

Sources below were accessed on 2026-12-03. OpenWrt code links use the
`v25.12.6` tag. Raspberry Pi source links use documentation commit
`dca9d9cedacc285d6376b89a3079dfea04a304d2`; those describe vendor behavior,
not this installation's verified state.

[releases]: https://downloads.openwrt.org/releases/
[profiles]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/profiles.json
[stock-manifest]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/openwrt-25.12.6-bcm27xx-bcm2711.manifest
[feed-base]: https://downloads.openwrt.org/releases/25.12.6/packages/aarch64_cortex-a72/base/index.json
[feed-luci]: https://downloads.openwrt.org/releases/25.12.6/packages/aarch64_cortex-a72/luci/index.json
[feed-packages]: https://downloads.openwrt.org/releases/25.12.6/packages/aarch64_cortex-a72/packages/index.json
[feed-target]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/packages/index.json
[feed-kmods]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/kmods/6.12.112-1-46807ee337a11df7be7d383dc0872b8e/index.json
[asu-schema]: https://sysupgrade.openwrt.org/openapi.json
[sums]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/sha256sums
[sums-signature]: https://downloads.openwrt.org/releases/25.12.6/targets/bcm27xx/bcm2711/sha256sums.asc
[notes-initial]: https://openwrt.org/releases/25.12/notes-25.12.0
[notes-current]: https://openwrt.org/releases/25.12/notes-25.12.6
[image-recipe]: https://github.com/openwrt/openwrt/blob/v25.12.6/target/linux/bcm27xx/image/Makefile
[usb-modules]: https://github.com/openwrt/openwrt/blob/v25.12.6/package/kernel/linux/modules/usb.mk
[net-modules]: https://github.com/openwrt/openwrt/blob/v25.12.6/package/kernel/linux/modules/netdevices.mk
[pi-eeprom]: https://github.com/raspberrypi/documentation/blob/dca9d9cedacc285d6376b89a3079dfea04a304d2/documentation/asciidoc/computers/raspberry-pi/boot-eeprom.adoc
[pi-boot]: https://github.com/raspberrypi/documentation/blob/dca9d9cedacc285d6376b89a3079dfea04a304d2/documentation/asciidoc/computers/raspberry-pi/eeprom-bootloader.adoc
[pi-power]: https://github.com/raspberrypi/documentation/blob/dca9d9cedacc285d6376b89a3079dfea04a304d2/documentation/asciidoc/computers/raspberry-pi/power-supplies.adoc
