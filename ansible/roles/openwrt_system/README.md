# openwrt_system

Configure OpenWrt system settings: hostname, timezone, and NTP synchronization.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_system_hostname` | `"OpenWrt"` | System hostname (max 63 characters, DNS label format) |
| `openwrt_system_timezone_name` | `"UTC"` | Timezone name (e.g., `"Europe/Paris"`, `"America/New_York"`) |
| `openwrt_system_timezone_rule` | `"UTC"` | POSIX timezone rule (e.g., `"CET-1CEST,M3.5.0,M10.5.0/3"`) |
| `openwrt_system_ntp_enabled` | `true` | Enable or disable NTP client |
| `openwrt_system_ntp_servers` | `[pool servers]` | List of NTP server hostnames or IP addresses |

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
    openwrt_system_ntp_servers:
      - "0.pool.ntp.org"
      - "1.pool.ntp.org"
```

## Notes

- The timezone rule must match the timezone name (e.g., `Europe/Paris` → `CET-1CEST,...`)
- NTP servers are configured in the `system.ntp` section
- Changes are committed and the system service is reloaded only when settings change