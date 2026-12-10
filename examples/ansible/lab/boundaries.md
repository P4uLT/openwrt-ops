# Lab boundaries and evidence

Explanation of what the Molecule guest proves, and what stays out of scope.
The [run guide](README.md) explains how to run the lab; the
[file reference](reference.md) maps every file.

## Why these boundaries

The lab exists to test that Ansible can set up parts of OpenWrt before the
project touches the Pi. It is not an OpenWrt benchmark, and it does not
qualify a router. Every guard below maps to one concrete risk: a guest that
escapes its isolation, a cleanup that acts on something it does not own, or
evidence that a failed run would fake.

## QEMU guest boundary

- One disposable VM per run: nonroot KVM, one per-run raw disk, one
  `user` netdev with `restrict=on,ipv6=off`, and a single
  `127.0.0.1` host forward. No bridged or public listener, no shared host
  files, no guest egress.
- SSH is pinned, not trusted on first use: the dropbear host key is read
  over the serial console before any connection, password and
  root-password authentication are disabled, and the ephemeral client key
  is the only credential. A per-run nonce file proves the session reaches
  this invocation's guest.
- Destroy proves ownership before it acts: the recorded process identity is
  compared against the live process before any signal, and the listener,
  disk, and key removals are checked before the receipt is forgotten.
- The guest deliberately deviates from `--network none`: QEMU user
  networking provides the loopback-forwarded SSH transport. `restrict=on`
  is enforced by QEMU, not by a guest configuration.

The serial console is bootstrap-only: one-shot configuration through
`files/bootstrap_console.py` and the host-key read. All later traffic uses the
pinned SSH session.

## Scope of the evidence

The QEMU scenario tests the pinned OpenWrt release and five roles:
the [openwrt_system role](../../../ansible/roles/openwrt_system/README.md), the
[openwrt_firewall role](../../../ansible/roles/openwrt_firewall/README.md),
the [openwrt_wireless role](../../../ansible/roles/openwrt_wireless/README.md),
the [openwrt_dhcp role](../../../ansible/roles/openwrt_dhcp/README.md), and
the [openwrt_network role](../../../ansible/roles/openwrt_network/README.md).
For the system role it proves the hostname and timezone reach both UCI and the
running kernel, and survive a guest reboot. For the firewall and wireless
roles it proves UCI contents against a synthetic fixture: which section and
option each write reaches, what the role preserves, which entries it skips,
and which it refuses. For the DHCP role it proves a reservation is reused by
its `option name`, a second converge leaves no pending changes, and an
ambiguous name or an identifier another reservation holds is refused. For the
network role it proves the converge delta reached the seeded wan section and
the globals ULA prefix, the LAN lifeline kept its bootstrap values, the empty
wan6 input skipped its write, and an empty or null value is refused before
the first write. It proves no packet handling and no radio coming up, because
the assertions read UCI contents rather than the kernel's rules or a radio's
state. The network run exercises the commit-and-reload handler with the guest
still reachable; network values surviving a reboot is out of scope. It proves
no successful wireless reload either: the image carries no `wifi-scripts`, so
the wireless run stages and the refusal to apply without `/sbin/wifi` is the
only reload case that role can show. It does not prove NTP synchronization
(the guest has no upstream NTP reachability under its loopback-only boundary),
full time-zone data (the image ships the POSIX fallback only), the BGP role,
or any router or Pi qualification.

The CLI migration path keeps its Go unit tests and the offline `task verify`
smoke, but no lab exercises `migration apply` end to end anymore.