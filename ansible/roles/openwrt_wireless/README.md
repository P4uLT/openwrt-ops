# openwrt_wireless

Configure the OpenWrt 2.4GHz radio (`radio0`). A second radio is not
implemented yet.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_wireless_country` | `"FR"` | Regulatory domain country code (affects available channels and power) |
| `openwrt_wireless_disabled` | `false` | Disable all wireless interfaces when `true` |
| `openwrt_wireless_radio0_enabled` | `true` | Enable or disable 2.4GHz radio |
| `openwrt_wireless_radio0_ssid` | `"OpenWrt"` | 2.4GHz network name (SSID) |
| `openwrt_wireless_radio0_mode` | `"ap"` | 2.4GHz mode: `ap`, `station`, or `mesh` |
| `openwrt_wireless_radio0_channel` | `"auto"` | 2.4GHz channel (1-14) or `auto` |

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

## Notes

- This role configures `radio0` settings only. It does not touch `radio1`, and
  the WPA passphrase needs separate configuration
- Country code affects available channels and transmit power
- Channel `auto` lets OpenWrt select the least congested channel
- Changes are committed and the wireless service is reloaded only when settings change