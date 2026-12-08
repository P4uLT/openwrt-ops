# openwrt_network

Configure OpenWrt network interfaces: LAN, WAN, and WAN6.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_network_lan_ip` | `"192.168.1.1"` | LAN IP address |
| `openwrt_network_lan_netmask` | `"255.255.255.0"` | LAN netmask |
| `openwrt_network_lan_protocol` | `"static"` | LAN protocol (static/dhcp) |
| `openwrt_network_wan_protocol` | `"dhcp"` | WAN protocol (dhcp/static/pppoe) |
| `openwrt_network_wan6_protocol` | `""` | WAN6 protocol (dhcpv6), empty to skip |
| `openwrt_network_globals_ula_prefix` | `""` | IPv6 ULA prefix, empty to skip |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_network
  vars:
    openwrt_network_lan_ip: "10.0.0.1"
    openwrt_network_lan_netmask: "255.255.255.0"
    openwrt_network_wan_protocol: "dhcp"
    openwrt_network_wan6_protocol: "dhcpv6"
    openwrt_network_globals_ula_prefix: "fd12:3456:789a::1/64"
```

## Handler

This role commits changes and reloads the network service only when settings change.