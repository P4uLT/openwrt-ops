# openwrt_system

Configure OpenWrt system settings: hostname, timezone, and NTP.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_system_hostname` | `"OpenWrt"` | System hostname |
| `openwrt_system_timezone_name` | `"UTC"` | Timezone name (zonename) |
| `openwrt_system_timezone_rule` | `"UTC"` | Timezone POSIX rule |
| `openwrt_system_ntp_enabled` | `true` | Enable/disable NTP |
| `openwrt_system_ntp_servers` | `[pool servers]` | List of NTP servers |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_system
  vars:
    openwrt_system_hostname: "main-router"
    openwrt_system_timezone_name: "Europe/Paris"
    openwrt_system_timezone_rule: "CET-1CEST,M3.5.0,M10.5.0/3"
    openwrt_system_ntp_enabled: true
```

## Handler

This role triggers a system reload when settings change.