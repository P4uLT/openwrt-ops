# Review a firmware candidate

Use this method to distinguish a candidate worth preparing from an image
qualified for production. It covers source review before a build request,
not installation or restoration. Keep configuration migration separate
from the first isolated boot baseline.

The [Raspberry Pi 4 worked example](../examples/rpi4/firmware-review.md)
records dated findings for one public manifest. Its package list isn't a
universal recommendation.

## Keep documentation, examples, and local evidence separate

| Location | Purpose |
| --- | --- |
| `docs/` | Tool behavior, review methods, limits, and safety conditions that another reader can use. |
| `examples/` | Public worked examples with their own manifests and scope. |
| Ignored `private/` | Deployment manifests, backups, build receipts, artifacts, and device findings. |

Use synthetic inputs for committed tests. Don't publish private-backup
contents, member inventories, or local deployment findings as example data.

## CLI support

`validate`, `asu prepare`, and `asu submit` currently accept the Raspberry Pi 4
manifest contract: target `bcm27xx/bcm2711`, profile `rpi-4`, and a 1024 MiB
rootfs request. This is a tooling limit, not a deployment default or a claim
of hardware qualification. The CLI doesn't verify package availability.
See the [ASU CLI reference](asu-build-service.md#cli-support) for status,
fetch, and image verification limits.

## Establish the fresh-image baseline

1. Select the latest stable release supported by the intended target from
   [OpenWrt's release index](https://downloads.openwrt.org/releases/).
   Record the exact version, target, profile, and intended filesystem.
   Recheck them when preparing a later build; don't assume a dated example
   remains current.
2. Review release notes, known issues, security status, and available support
   information. Record any limits in that review, including sources that
   couldn't be checked.
3. Compare the requested list with the release's `profiles.json`:
   `default_packages` plus the selected profile's `device_packages`.
   Label requests already declared by the profile separately from requests
   outside those defaults. Check whether the ASU request retains defaults.
   Then check availability in the architecture and target feeds, including
   matching kernel/ABI versions. Record sources, dates, and discrepancies.
4. Check driver families against the selected adapter's bus and identity.
   A package's presence doesn't prove that the adapter is supported.
5. Check published build constraints against the
   [ASU request schema](https://sysupgrade.openwrt.org/openapi.json).
   Distinguish an accepted request field from a verified image property.
6. Record available checksums, signature formats, and trusted-key verification
   requirements. Publication of a signature isn't successful verification.
7. For a manifest within the [CLI support limits](#cli-support), set
   `MANIFEST_FILE` to its path. Run this check from the repository root:

   ```sh
   MISE_OFFLINE=1 mise exec -- task firmware:validate MANIFEST="$MANIFEST_FILE"
   ```

   Success means the manifest matches the local contract. It doesn't solve
   dependencies, request a build, or qualify hardware.

Package availability doesn't establish that the package set builds or boots.
Use the [ASU workflow](../README.md#requesting-and-fetching-an-asu-image) to
prepare a request offline. Get separate approval before submitting it.

After an approved build, artifact identity, checksums, signatures, package
metadata, partition layout, and runtime behavior need their own verification.
Source review doesn't replace those checks or authorize flashing.

## Distinguish upstream defaults from additions

| Classification | Evidence | Meaning |
| --- | --- | --- |
| Declared default | General and device package lists in the exact release/profile metadata. | A repeated explicit request may be unnecessary when the build retains defaults. |
| Extra request | Requested name isn't in those declared lists. | An explicit selection, not proof it will be newly installed or is operationally necessary. |
| Dependency | Matching dependency metadata or a resolved build package list. | May already be pulled in; don't infer redundancy from a package name alone. |
| Present in another published image | A package manifest for that image or target. | Useful evidence, but not a substitute for the selected profile and build result. |

In the [ASU schema](https://sysupgrade.openwrt.org/openapi.json),
`diff_packages: false` retains defaults and treats requests as additions.
With `true`, requests are absolute and defaults outside the list are removed.
Don't change that flag as a package-list cleanup: it can remove essential
components. Likewise, don't replace omission with a negative package request.

Keep the distinction between firmware features and this repository's tooling:

| Provided upstream | Added by this repository |
| --- | --- |
| Package manager, UCI, network services, and target drivers | A public example manifest and an offline contract check. |
| Native configuration backup exported by LuCI or `sysupgrade -b` | Read-only local archive inventory and selected safety findings. |
| ASU build service and firmware artifacts | Request preparation, explicit submission and lookup, and verified download. |

The worked example records the exact native packages and explicit choices.
Don't present upstream features as functionality implemented by the CLI.

## Separate configuration migration

For a fresh image, use the package manager and repositories supplied by the
destination release. Don't make conversion of the old package database a
prerequisite. For the switch to apk, the
[OpenWrt release notes](https://openwrt.org/releases/25.12/notes-25.12.0)
distinguish custom-image package selection from configuration preservation
or reconstruction.

If settings or custom components are selected for reuse, review them against
the destination release before importing them:

| Selected material | Required review |
| --- | --- |
| UCI and service settings | Supported options, dependencies, collisions, and interface mapping. |
| Scripts that call `opkg` | Adaptation only if retained; consult the [official command comparison](https://openwrt.org/docs/guide-user/additional-software/opkg-to-apk-cheatsheet), not blind command-name substitution. |
| Old feeds, trust material, or package database | No automatic import into the fresh-image baseline; custom repositories need compatibility and trust review. |
| Custom packages | Destination-compatible builds if needed; don't assume IPK-to-APK conversion. |
| Boot, fan, or shutdown customization | Compatibility with the new image and actual hardware; no automatic copy. |

Preserve the original backup. The
[read-only backup audit](runbooks/audit-openwrt-backup.md) inventories archive
members and reports selected findings; it doesn't inspect scripts for opkg
calls, establish the installed package set, validate UCI semantics, or prove
restorability. A successful inventory isn't permission to restore the archive.

A dedicated opkg-to-apk adaptation is necessary only when retained components
actually depend on opkg behavior. Finding old opkg files alone doesn't
establish that dependency. The CLI currently audits backups; it doesn't
implement selective import or configuration apply.

## Keep production qualification separate

Use an isolated first boot to gather evidence about the image and hardware
before migrating selected settings. Package-list cleanup and optional tools
can follow that testing.

Safety-critical functions aren't optional improvements: boot and storage,
WAN mapping, power, cooling, shutdown, DHCP/DNS, IPv6, routing, firewall
behavior, and recovery need their own evidence before production cutover.
Don't stress a failing device as part of qualification.

Router contact needs an explicit validated host target and an SSH host key
verified out of band. Back up the device before any approved mutation.
Configuration apply, flashing, upgrading, rebooting, and network changes
require separate approval; none belongs in the offline verification gate.
