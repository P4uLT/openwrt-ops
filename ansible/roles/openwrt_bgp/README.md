# openwrt_bgp

Configure OpenWrt BGP routing using bird2.

**Note**: This role requires the `bird2` package to be installed first.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_bgp_enabled` | `false` | Enable BGP configuration |
| `openwrt_bgp_router_id` | `""` | BGP router ID |
| `openwrt_bgp_as_number` | `65000` | Local AS number |
| `openwrt_bgp_neighbors` | `[]` | List of BGP neighbors |
| `openwrt_bgp_networks` | `[]` | Networks to advertise |

## Example

```yaml
- hosts: routers
  roles:
    - openwrt_bgp
  vars:
    openwrt_bgp_enabled: true
    openwrt_bgp_router_id: "10.0.0.1"
    openwrt_bgp_as_number: 65001
```

## Handler

This role commits changes and restarts bird2 only when settings change.