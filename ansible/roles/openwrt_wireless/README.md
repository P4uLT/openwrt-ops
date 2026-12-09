# openwrt_wireless

Configure OpenWrt wireless radios through UCI. A radio is two sections: a
`wifi-device` that owns the hardware, and a `wifi-iface` that owns the
network. This role writes each option to the section that owns it.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_wireless_apply` | `true` | Whether the role reloads after committing. When `false` it writes and commits but does not reload; when `true` it requires `/sbin/wifi` first, but only if it has something to write |
| `openwrt_wireless_radios` | `[]` | The radios to manage. An empty list makes the role do nothing |

Each entry of `openwrt_wireless_radios` names two sections that already
exist, and carries the values for each:

| Key | Written to | Required | Description |
|-----|-----------|----------|-------------|
| `device` | — | yes | Name of the existing `wifi-device` section |
| `iface` | — | yes | Name of the existing `wifi-iface` section |
| `country` | `wifi-device` | no | See [the three country intentions](#the-three-country-intentions) |
| `channel` | `wifi-device` | yes | Channel number, or `auto` |
| `disabled` | `wifi-device` | no | `true` or `false`. Omitted means left alone |
| `ssid` | `wifi-iface` | yes | Network name |
| `mode` | `wifi-iface` | yes | `ap`, `station`, `mesh`, and the other modes wifi-scripts defines |

```yaml
- hosts: routers
  roles:
    - openwrt_wireless
  vars:
    openwrt_wireless_radios:
      - device: radio0
        iface: default_radio0
        country: FR
        channel: auto
        ssid: MyNetwork
        mode: ap
      - device: radio1
        iface: default_radio1
        country: FR
        channel: 36
        ssid: MyNetwork-5G
        mode: ap
```

The default radio list is empty. The role carries no hardware identifiers and
does not edit a radio it was not told about, so a playbook that wants wireless
has to say which radios and which interfaces.

## Validation

Every entry is checked before the role reads or writes anything, and a bad
entry is refused rather than written. The message names the field and what it
has to be; it never repeats the value, because an entry carries an SSID and a
validation error is the wrong place to print one.

- `device`, `iface`, `ssid` and `mode` must be non-blank strings
- `channel` must be a non-blank string or an integer
- `disabled`, when present, must be a boolean
- `country` follows the three intentions below

A null, a blank string, a boolean where a string belongs, and a number where
a boolean belongs are all refused. That is deliberate: UCI reads a null or an
empty string as loss of the option and a list as a list mutation, so a value
that arrived by accident must never reach a write as a removal.

## The three country intentions

`country` has three distinct meanings and they are kept apart.

| Written | Meaning |
|---------|---------|
| absent | leave whatever the router stores alone |
| a non-blank string | write that country |
| `''` | remove the stored setting |

Removing the stored setting is what the role does. It makes **no** claim that
the active regulatory domain is reset: that is decided by `wifi-scripts` and
by host firmware, and a device without `wifi-scripts` has no domain to reset.
A null or a whitespace-only `country` is refused, not treated as a removal.

## Applying and staging

A converged run writes, commits, and then reloads. The commit runs whenever a
write changed something. The reload runs only when `openwrt_wireless_apply` is
`true`, so a run that changed nothing reloads nothing.

Upstream ships no `/etc/init.d/wireless`, so the reload is not a service
reload. `wifi-scripts` provides `/sbin/wifi`, and the role runs
`/sbin/wifi reload`. That verb asks netifd to re-read its configuration, so it
is a **global reload request**, not a reload of the radios this role manages.
The role cannot say which interfaces that touches, and it makes no claim about
their resulting state: association, band and channel selection are decided by
`wifi-scripts` and by firmware, not by this role.

### The preflight

When `openwrt_wireless_apply` is `true` and the role has at least one entry it
can write, it checks that `/sbin/wifi` is executable **before it writes
anything**, and refuses if it is not.

The guard is the entries the role can actually write, not the list it was
given. A run whose every entry is skipped writes nothing and activates nothing,
so refusing there would turn the documented [skip](#skips) into a fatal error
for a prerequisite the run never needed. An empty list is a no-op and never
reaches the check either.

The check exists for a quiet failure. A commit succeeds, the reload fails, and
the writes stay. The next run finds the configuration already matching,
notifies no handler, and the activation never happens: the router reads as
converged while still running the old configuration. Refusing before the first
write is what keeps that from becoming a configuration an operator believes is
live.

The check proves the binary is there and executable. It proves **nothing**
about whether a later reload succeeds. A valid binary can still fail to reload,
and that failure is not rolled back: the commit has already happened, and
rerunning the role does not retry the reload, because nothing changed. Arrange
a reload or a reboot separately when that matters.

### Staging

With `openwrt_wireless_apply: false` the role writes and commits and does not
reload. The configuration is on disk but not active, and it takes effect on
the next reload or reboot. That is a supported way to prepare a router, and it
is also what lets a device without `wifi-scripts` be configured at all.

Staging persists. Switching `openwrt_wireless_apply` to `true` later will not
schedule a reload on its own, because a run with no UCI change notifies
nothing. An operator who staged deliberately has to arrange the reload or the
reboot themselves.

## What the role does not do

**It does not create sections.** It manages existing ones. A `wifi-device`
without `type`, `phy` and `path`, or an interface without a network and no
security, is a skeleton rather than a configuration, and creating interfaces
belongs to a contract where the link is stated at creation time.

**It never writes `device`.** That option is the link between an interface
and its radio. Upstream reads it as an array and supports MLO, while a
scalar write replaces a list, so rewriting the link on every convergence
could quietly flatten a deliberate multi-device interface. The role reads the
existing link and checks it instead.

**It makes no claim about band-to-radio mapping.** Upstream orders candidate
bands `60G`, `6G`, `5G`, `2G` and takes the first match, so which band a
radio carries is not fixed by its name or its index. Do not infer a band from
`radio0` or `radio1`, and do not expect the role to.

**It does not configure security.** `encryption` and `key` are not in the
radio list and are left exactly as they are.

## Skips

An entry the role cannot verify is skipped, not fatal. The run continues,
reports what it skipped and why, and leaves both sections of that pair alone
while the entries it can verify still converge. An entry is skipped when:

- no unique `wifi-device` section carries the declared `device` name
- no unique `wifi-iface` section carries the declared `iface` name
- the interface carries no `device` option to verify
- the interface's `device` option is not exactly the declared device, whether
  it names a different radio or names several

The device and interface identifiers must each appear once across the list.
Duplicate identifiers are refused before anything is read or written.

That refusal has a cost worth knowing about. One entry per device means a
router that carries two networks on one radio cannot be expressed: the second
entry would write the same `country`, `channel` and `disabled` to the same
section as the first, and the last one written would win. Two interfaces on
one radio need a role change, not a longer list.

## Notes

- The role refuses a configuration UCI cannot parse. That failure makes every
  lookup match nothing, which would otherwise be reported as a radio the role
  cannot verify, so the load is checked first and reported as a load failure.
  A configuration file that is **not there at all** is not refused: UCI reads a
  missing package as empty, so such a guest is reported as a set of radios the
  role cannot verify. Closing that gap needs a file-existence module, and an
  OpenWrt guest has no Python for one to run on.
- Writes suppress their diff. The diff a UCI module builds serialises the
  whole section, including options this role never writes, and an interface
  carries an encryption key. Suppressing it on every write is what keeps a key
  out of a run log even when the operator runs with `--diff`.
- Changes are committed only when a write changed something, and the reload
  only when the role was asked to apply. See
  [applying and staging](#applying-and-staging).
- Section names may not contain a hyphen. UCI rejects one and takes the whole
  configuration file down with it.
- One radio is a supported invocation. A run that names a single radio leaves
  the others alone.