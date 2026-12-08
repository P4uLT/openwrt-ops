# openwrt_wireless

Configure OpenWrt wireless interfaces (WiFi).

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_wireless_country` | `"FR"` | Regulatory domain country code |
| `openwrt_wireless_disabled` | `false` | Disable all wireless interfaces |
| `openwrt_wireless_radio0_enabled` | `true` | Enable 2.4GHz radio |
| `openwrt_wireless_radio0_ssid` | `"OpenWrt"` | 2.4GHz network name |
| `openwrt_wireless_radio0_mode` | `"ap"` | 2.4GHz mode (ap/station/mesh) |
| `openwrt_wireless_radio0_channel` | `"auto"` | 2.4GHz channel |
| `openwrt_wireless_radio1_enabled` | `false` | Enable 5GHz radio |
| `openwrt_wireless_radio1_ssid` | `"OpenWrt-5G"` | 5GHz network name |
| `openwrt_wireless_radio1_mode` | `"ap"` | 5GHz mode |
| `openwrt_wireless_radio1_channel` | `"auto"` | 5GHz channel |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_wireless
  vars:
    openwrt_wireless_country: "FR"
    openwrt_wireless_radio0_ssid: "MyNetwork"
    openwrt_wireless_radio0_channel: "6"
```

## Handler

This role commits changes and reloads the wireless service only when settings change.