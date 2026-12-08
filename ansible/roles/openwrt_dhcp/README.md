# openwrt_dhcp

Configure OpenWrt DHCP server and DNS settings using dnsmasq.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_dhcp_lan_enabled` | `true` | Enable or disable DHCP server on LAN |
| `openwrt_dhcp_lan_start` | `100` | DHCP pool start offset (relative to LAN IP) |
| `openwrt_dhcp_lan_limit` | `150` | Maximum number of DHCP leases |
| `openwrt_dhcp_lan_leasetime` | `"12h"` | DHCP lease duration |
| `openwrt_dhcp_dns_forwarding` | `"1.1.1.1"` | DNS forwarder for upstream queries |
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
      - name: "pi3b-klipper"
        ip: "10.116.146.220"
        mac: "B8:27:EB:C0:CD:17"
```

## Notes

- DHCP pool addresses are calculated as: `LAN_IP + start` to `LAN_IP + start + limit`
- Static hosts require the device's MAC address in `AA:BB:CC:DD:EE:FF` format
- Changes are committed and dnsmasq is restarted only when settings change