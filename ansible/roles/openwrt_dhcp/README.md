# openwrt_dhcp

Configure the OpenWrt LAN DHCP server and static host reservations through
dnsmasq. DNS forwarding is not implemented yet.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_dhcp_lan_enabled` | `true` | Enable or disable DHCP server on LAN |
| `openwrt_dhcp_lan_start` | `100` | DHCP pool start offset (relative to LAN IP) |
| `openwrt_dhcp_lan_limit` | `150` | Maximum number of DHCP leases |
| `openwrt_dhcp_lan_leasetime` | `"12h"` | DHCP lease duration |
| `openwrt_dhcp_static_hosts` | `[]` | List of static host reservations (see format below) |

## Static hosts format

```yaml
openwrt_dhcp_static_hosts:
  - name: "device1"
    ip: "192.168.1.100"
    mac: "AA:BB:CC:DD:EE:FF"
  - name: "device2"
    ip: "192.168.1.101"
    mac: "11:22:33:44:55:66"
```

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_dhcp
  vars:
    openwrt_dhcp_lan_start: 100
    openwrt_dhcp_lan_limit: 150
    openwrt_dhcp_static_hosts:
      - name: "printer"
        ip: "192.0.2.20"
        mac: "02:00:00:00:00:0a"
```

## Notes

- `start` and `limit` are offsets inside the LAN subnet, not absolute addresses
- The role matches existing `config host` sections by `option name`, including
  anonymous sections. For a unique match with the same single MAC, it updates
  only the IP. It does not rename the section or change other options.
- If no reservation matches, the role uses the desired name as the UCI section
  identifier. Use letters, digits, or underscores in reservation names.
- MAC addresses use colon-separated hex pairs. Case does not matter when
  matching an existing reservation. The role refuses ambiguous names and
  existing matches with a different or multiple MAC addresses.
- Use the existing reservation name when importing. This role does not
  reconcile reservations with different names for the same MAC. Do not edit
  or reorder DHCP sections while the role runs.
- A reservation name is also refused when a UCI section already holds that
  identifier with a different reservation: the role never adopts a section
  belonging to another host.
- A matching reservation that carries no MAC address aborts the run rather
  than being adopted.
- Changes are committed and dnsmasq is restarted only when settings change
