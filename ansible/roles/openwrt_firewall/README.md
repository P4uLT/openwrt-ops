# openwrt_firewall

Configure OpenWrt firewall zones and forwarding policies.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_firewall_lan_input` | `"ACCEPT"` | Policy for traffic destined to the router from LAN |
| `openwrt_firewall_lan_output` | `"ACCEPT"` | Policy for traffic from the router to LAN |
| `openwrt_firewall_lan_forward` | `"ACCEPT"` | Policy for traffic forwarded between LAN and other zones |
| `openwrt_firewall_wan_input` | `"REJECT"` | Policy for traffic destined to the router from WAN |
| `openwrt_firewall_wan_output` | `"ACCEPT"` | Policy for traffic from the router to WAN |
| `openwrt_firewall_wan_forward` | `"REJECT"` | Policy for traffic forwarded between WAN and other zones |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_firewall
  vars:
    openwrt_firewall_wan_input: "REJECT"
    openwrt_firewall_wan_forward: "REJECT"
```

## Notes

- Valid policies: `ACCEPT`, `REJECT`, `DROP`
- Default configuration is secure: WAN input and forward are rejected
- Changing WAN input to `ACCEPT` exposes the router to the internet
- This role only configures zone policies; detailed rules require additional configuration
- Changes are committed and the firewall is reloaded only when settings change