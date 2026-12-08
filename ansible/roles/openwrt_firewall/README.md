# openwrt_firewall

Configure OpenWrt firewall zones and forwarding policies.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_firewall_lan_input` | `"ACCEPT"` | LAN input policy |
| `openwrt_firewall_lan_output` | `"ACCEPT"` | LAN output policy |
| `openwrt_firewall_lan_forward` | `"ACCEPT"` | LAN forward policy |
| `openwrt_firewall_wan_input` | `"REJECT"` | WAN input policy |
| `openwrt_firewall_wan_output` | `"ACCEPT"` | WAN output policy |
| `openwrt_firewall_wan_forward` | `"REJECT"` | WAN forward policy |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_firewall
  vars:
    openwrt_firewall_wan_input: "REJECT"
    openwrt_firewall_wan_forward: "REJECT"
```

## Handler

This role commits changes and reloads the firewall only when settings change.