# openwrt_network

Configure OpenWrt network interfaces: LAN, WAN, and WAN6 (IPv6).

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_network_lan_ip` | `"192.168.1.1"` | LAN interface IPv4 address |
| `openwrt_network_lan_netmask` | `"255.255.255.0"` | LAN subnet mask |
| `openwrt_network_lan_protocol` | `"static"` | LAN protocol: `static` or `dhcp` |
| `openwrt_network_wan_protocol` | `"dhcp"` | WAN protocol: `dhcp`, `static`, or `pppoe` |
| `openwrt_network_wan6_protocol` | `"dhcpv6"` | WAN6 protocol: `dhcpv6`, `static`, or `pppoe`; empty to skip |
| `openwrt_network_globals_ula_prefix` | `""` | IPv6 ULA prefix (e.g., `fd12:3456:789a::1/64`); empty to skip |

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

## Notes

- LAN changes require careful planning: changing the IP may disconnect your SSH session
- A required LAN or WAN value that is empty or not a string is refused before the first write: UCI reads an empty value as a request to delete the option
- A section the configuration does not carry is refused too: the role never creates one
- WAN protocol `pppoe` requires additional configuration (username, password) not covered by this role
- WAN6 and ULA prefix are optional; leave them empty if you don't need IPv6, and give them a string when you do: a non-string value there is refused too
- Changes are committed and the network service is reloaded only when settings change
