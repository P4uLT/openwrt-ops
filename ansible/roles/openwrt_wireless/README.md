# openwrt_wireless

Configure OpenWrt wireless interfaces (WiFi) for 2.4GHz and 5GHz radios.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_wireless_country` | `"FR"` | Regulatory domain country code (affects available channels and power) |
| `openwrt_wireless_disabled` | `false` | Disable all wireless interfaces when `true` |
| `openwrt_wireless_radio0_enabled` | `true` | Enable or disable 2.4GHz radio |
| `openwrt_wireless_radio0_ssid` | `"OpenWrt"` | 2.4GHz network name (SSID) |
| `openwrt_wireless_radio0_mode` | `"ap"` | 2.4GHz mode: `ap`, `station`, or `mesh` |
| `openwrt_wireless_radio0_channel` | `"auto"` | 2.4GHz channel (1-14) or `auto` |
| `openwrt_wireless_radio1_enabled` | `false` | Enable or disable 5GHz radio |
| `openwrt_wireless_radio1_ssid` | `"OpenWrt-5G"` | 5GHz network name (SSID) |
| `openwrt_wireless_radio1_mode` | `"ap"` | 5GHz mode: `ap`, `station`, or `mesh` |
| `openwrt_wireless_radio1_channel` | `"auto"` | 5GHz channel (36-165) or `auto` |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_wireless
  vars:
    openwrt_wireless_country: "FR"
    openwrt_wireless_radio0_ssid: "MyNetwork"
    openwrt_wireless_radio0_channel: "6"
    openwrt_wireless_radio1_enabled: true
    openwrt_wireless_radio1_ssid: "MyNetwork-5G"
```

## Notes

- This role configures radio settings only; WPA/WPA2 passphrase requires additional configuration
- Country code affects available channels and transmit power
- Channel `auto` lets OpenWrt select the least congested channel
- Changes are committed and the wireless service is reloaded only when settings change