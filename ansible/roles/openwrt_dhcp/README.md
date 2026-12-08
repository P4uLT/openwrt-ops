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
- Each static host becomes one `config host` section, matched by its name
- Static hosts require the device's MAC address in `AA:BB:CC:DD:EE:FF` format
- Changes are committed and dnsmasq is restarted only when settings change