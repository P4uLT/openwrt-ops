# openwrt_bgp

Configure OpenWrt BGP routing using bird2.

**Prerequisite**: This role requires the `bird2` package to be installed first.

## Status

This role targets no verifiable upstream packaging: no 25.12.6 feed
package consumes a `bird` UCI config for BGP. bird2, bird3, and frr
ship native configuration files — bird2 uses `/etc/init.d/bird` and
`/etc/bird.conf`, not UCI — so the role awaits a contract redesign
(daemon choice, config format) and does not converge until then.

## Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `openwrt_bgp_enabled` | `false` | Enable or disable BGP configuration |
| `openwrt_bgp_router_id` | `""` | BGP router ID (IPv4 address, e.g., `"10.0.0.1"`) |
| `openwrt_bgp_as_number` | `65000` | Local AS number (private: 64512-65534, public: <64512) |
| `openwrt_bgp_neighbors` | `[]` | List of BGP neighbors (not yet implemented) |
| `openwrt_bgp_networks` | `[]` | Networks to advertise (not yet implemented) |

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

## Notes

- This role is a placeholder; full BGP configuration (neighbors, networks) requires additional work
- bird2 configuration files are typically in `/etc/bird/` and require manual tuning
- AS number 65000 is a private AS number; use public AS numbers for internet peering
- Changes are committed and bird2 is restarted only when settings change