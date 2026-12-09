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

## How zones are addressed

Firewall4 writes zone sections anonymously. `/etc/config/firewall` holds a bare
`config zone` and keeps the identity in `option name`, so there is no section
called `lan` to write to and a literal section name addresses nothing.

The role resolves each managed zone by the `option name` it carries before
writing any policy, and refuses the whole run when a name matches no section or
more than one. It never creates a zone.

The identifier a write uses is a position such as `@zone[1]`, not an identity.
Two consequences follow:

- Positions are not identities. Reordering or editing `/etc/config/firewall`
  while a play runs can aim a write at a different but still valid zone, so the
  role assumes nothing touches that file between the resolve and the write.
- A router may carry zones this role does not manage. It leaves them alone.

## Notes

- Valid policies: `ACCEPT`, `REJECT`, `DROP`. An empty or null value is refused
  before anything is written: an explicit set with nothing to write deletes the
  option rather than setting it
- Default configuration is secure: WAN input and forward are rejected
- Changing WAN input to `ACCEPT` exposes the router to the internet
- This role only configures zone policies; detailed rules require additional configuration
- Changes are committed and the firewall is reloaded only when settings change
- The role manages the `lan` and `wan` zones only; extra zones are neither
  managed nor refused
