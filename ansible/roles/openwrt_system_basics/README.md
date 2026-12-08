# openwrt_system_basics

Guard the OpenWrt `system` UCI options that a plan approves: hostname, zone
name, timezone, and the NTP client policy. The role reads the native state,
plans option-level changes offline, and either reports them (`preview`) or
stages, commits once, and reloads once (`apply`). It never touches options
outside the planned set and never guesses a value.

## Inputs

| Variable | Contract |
| --- | --- |
| `openwrt_system_basics_mode` | `preview` (default) or `apply`. Any other value fails. |
| `openwrt_system_basics_desired` | Required desired state: `hostname`, `zonename`, `timezone`, and `ntp`. Exactly these fields; a missing or extra field fails. |
| `openwrt_system_basics_expected_raw` | Optional sealed baseline: the SHA-256 of the committed `/etc/config/system` the plan approved. When non-empty, the role refuses a differing committed file before any write. |

The `ntp` field carries exactly one policy:

- `{"policy": "preserve"}` leaves every NTP option unchanged.
- `{"policy": "static_client", "servers": [...]}` stages the managed client
  options with the ordered peer list. It refuses when the device already
  serves NTP (`ntp_server_active`).

A hostname follows the DNS label rules and stays at most 63 characters. A
`zonename`/`timezone` pair must be release-validated; the pinned release
supports `UTC`, `Etc/GMT-3` (`<+03>-3`), and `Europe/Brussels`
(`CET-1CEST,M3.5.0,M10.5.0/3`).

## Behavior

- Reads are Python-free: `community.openwrt` ubus and UCI commands read the
  release, the typed `system` values, pending edits, and the committed file
  digest.
- Planning is controller-side and offline. Refusals carry a stable reason
  code and no input values: `invalid_input`, `invalid_section`,
  `unsupported_release`, `staged_conflict`, `stale_baseline`, and
  `ntp_server_active`.
- `preview` reports the plan and writes nothing. `apply` re-reads the
  baseline immediately before staging, stages only the planned options,
  commits once, and triggers one explicit native reload handler. A no-op
  plan and check mode never reload.
- After the reload, the role requires the kernel hostname to be active.
- If apply fails after a commit, the role restores the sealed preimage and
  records `openwrt_system_basics_recovery` as `recovery verified` or
  `recovery unverified`.

## Example

The [QEMU lab](../../../examples/ansible/lab/README.md#run-the-qemu-lab)
binds a synthetic desired state and applies it:

```yaml
- name: Converge system settings on the disposable guest
  hosts: lab-guest
  tasks:
    - name: Apply the system basics role
      ansible.builtin.include_role:
        name: openwrt_system_basics
      vars:
        openwrt_system_basics_mode: apply
        openwrt_system_basics_desired:
          hostname: qemu-lab
          zonename: Etc/GMT-3
          timezone: <+03>-3
          ntp:
            policy: preserve
```

## Evidence and limits

The QEMU lab proves the apply path end to end on the pinned official image
with a synthetic desired state: staged options, one commit, one reload,
`changed=0` on the second run, and exact persisted settings across a real
guest reboot. It does not prove NTP synchronization (the `static_client`
path is offline-tested only), full timezone data (the image ships the POSIX
fallback only), DHCP/DNS behavior, or any router qualification. See the
[lab boundaries](../../../examples/ansible/lab/boundaries.md) for the exact
scope of each guest's evidence.