# Import and plan selected OpenWrt DHCP/DNS records

Create a selection template from a reviewed native backup, import the records
you choose, and preview owned changes. These commands do not contact a router,
run Ansible, or apply changes.

## Audit the backup and select records

1. Complete [local setup](../../README.md#install). From the repository root,
   build the CLI offline:

   ```sh
   MISE_OFFLINE=1 mise exec -- task build:bin
   ```

2. Keep the backup, selection, candidate, baseline, and any plan under a
   protected, Git-ignored directory in `private/ansible/`. Use a directory
   only you can write to, with access restricted to you. Set `BACKUP` to the
   path of an unchanged native `.tar.gz` export from LuCI or `sysupgrade -b`.
   Verify the source separately. Do not use a rescue ZIP or a rebuilt archive.
3. Run the [audit](audit-openwrt-backup.md) and review the findings privately.
   Its output includes paths, so keep it out of shared logs.

   ```sh
   ./build/openwrt-ops backup audit -- "$BACKUP"
   ```

4. Set `SELECTION` to a new path in the protected directory. Use the same
   unchanged archive that you audited:

   ```sh
   ./build/openwrt-ops migration template --backup "$BACKUP" --output "$SELECTION"
   ```

   The template command is silent on success. Its file lists each selectable
   UCI type and index, with the original section identifier in the `id`
   placeholder. Named sections use the UCI name. Anonymous sections use a
   locator such as `@host[1]`. Indices start at zero within each type and
   still count skipped headers, so they can have gaps. The file contains no
   option values. Keep it private: section identifiers may be sensitive.
   The template does not verify the source or prove that all rows can be
   imported together.

5. Review the selected sections privately against the unchanged archive.
   Remove unwanted rows. Replace each remaining `id` placeholder with a
   unique managed ID. Leave each `type` and `index` unchanged. The importer
   rejects unedited placeholders. If a selected reservation publishes a name,
   verify the local DNS suffix separately and set `local_dns_suffix`.

6. Set `CANDIDATE` to a new path in the protected directory and import:

   ```sh
   ./build/openwrt-ops migration import --backup "$BACKUP" \
     --selection "$SELECTION" --output "$CANDIDATE"
   ```

   Import is silent on success. Review the candidate before using it as
   desired state. The candidate is JSON, not a UCI restore file. Import does
   not establish baseline ownership. A rejected archive or selection produces
   no candidate. Do not strip unsupported options just to make import succeed.

## Plan against a reviewed baseline

- **Desired:** the records you want on the router.
- **Baseline:** the records the router has today, each marked `owned` true or false.

1. Set `DESIRED` to the path of a reviewed candidate or an authored desired
   file. Set `BASELINE` to the path of a separate, trusted baseline for the
   intended system. Use matching local DNS suffixes, or omit both if none is
   needed. Include all existing reservations and local names that could
   collide, whether owned or unowned. If the schema cannot represent a
   relevant entry or you cannot verify coverage, stop. A successful plan
   against incomplete or stale input does not establish live collision safety.
2. Print counts without saving a plan:

   ```sh
   ./build/openwrt-ops migration plan --desired "$DESIRED" --baseline "$BASELINE"
   ```

   To save the typed delta, set `PLAN` to a new path in the protected directory:

   ```sh
   ./build/openwrt-ops migration plan --desired "$DESIRED" \
     --baseline "$BASELINE" --output "$PLAN"
   ```

   Both forms print `create`, `update`, `delete`, and `unchanged` counts as a
   preview of owned changes. Add `--format json` to print the same
   [counts as a JSON object](../cli-reference.md#report-formats).
   With `--output`, counts appear only after successful publication. The
   [typed artifact](../cli-reference.md#migration-artifacts) can contain
   private record values. It is not executable and does not prove the
   baseline is current.

The [disposable lab](../../examples/ansible/lab/README.md) generates a plan
from its own synthetic fixtures. Do not pass real inputs or saved plans to it.

Use a local filesystem that supports hard links. All three commands accept
`-o` as shorthand for `--output`. They refuse existing destinations and
`--output -`. They write a new file with permissions no wider than `0600`,
without replacing an existing file or link.

## Try the workflow with the synthetic backup

From the repository root, with the CLI built, use the
[synthetic fixture](../../examples/ansible/synthetic-backup.tar.gz) and a
fresh temporary directory. This fixture is for local tests only.

```sh
DEMO=$(mktemp -d)
BACKUP=examples/ansible/synthetic-backup.tar.gz
SELECTION="$DEMO/selection.json"
CANDIDATE="$DEMO/candidate.json"
./build/openwrt-ops backup audit -- "$BACKUP"
./build/openwrt-ops migration template --backup "$BACKUP" --output "$SELECTION"
```

In `selection.json`, keep the `host` row for `source_client` and remove the
`hostrecord` and `domain` rows. Replace the placeholder with `client_a` and
add `local_dns_suffix`. The edited selection is:

```json
{
  "version": 1,
  "local_dns_suffix": "fixture.test",
  "select": [{"type": "host", "index": 0, "id": "client_a"}]
}
```

```sh
./build/openwrt-ops migration import --backup "$BACKUP" \
  --selection "$SELECTION" --output "$CANDIDATE"
./build/openwrt-ops migration plan --desired "$CANDIDATE" --baseline examples/ansible/baseline.json
```

Expected preview: `create=1 update=0 delete=0 unchanged=0`.

To try planning without importing, use the [authored synthetic pair](../../examples/ansible/README.md):

```sh
./build/openwrt-ops migration plan --desired examples/ansible/desired.json --baseline examples/ansible/baseline.json
```

Expected: `create=1 update=0 delete=0 unchanged=0`.

## Supported inputs and ownership rules

- Template and import scan the whole DHCP member. They accept `config TYPE [NAME]`,
  `option KEY VALUE`, and `list KEY VALUE` as separate lines with LF or CRLF.
  Arguments can be plain, single-quoted, or double-quoted. Types, section
  names, and option keys use ASCII letters, digits, or underscores. Comments
  start with `#` outside quotes. Both commands refuse escapes, continuations,
  concatenated tokens, and malformed statements anywhere in the member. They
  do not extract files or follow links in the archive.
- Selected `host` sections require one nonzero unicast 48-bit `mac` and one
  `ip` (IPv4); they allow one hostname label as `name` and `dns` of exactly
  `0` or `1`. JSON preserves omitted, false, and true `publish_dns`. True
  requires `name` and `local_dns_suffix`. Collision checks include both the
  short label and the full name when a reservation publishes DNS.
- Selected `hostrecord` and `domain` sections require one multi-label `name`
  and one `ip` (IPv4). Different DNS aliases can share an address. The same
  address rules apply to both kinds: no unspecified, multicast, limited
  broadcast, or IPv6 addresses. Import refuses duplicate options, lists in
  selected sections, tags, and instance-specific settings. CNAMEs, global
  resolver policy, and DHCP pools are outside the cohort.
- JSON inputs require `version: 1` and are limited to 8 MiB each. Keys are
  case-sensitive. Unknown or duplicate keys and `null` values are refused.
  Omit optional fields that are not set. Desired and baseline files require
  `records` arrays. Each record requires `id`, `type`, and `ipv4`. A `host`
  also requires `mac` and can specify `name` and `publish_dns`. A `hostrecord`
  or `domain` instead requires `name` and cannot specify `mac` or `publish_dns`.
  Baseline rows also require an `owned` boolean. The CLI normalizes MACs and
  DNS names to lowercase and removes one trailing dot from a DNS name or suffix.
- IDs for desired and owned records match `[a-z][a-z0-9_]{0,62}`. Unowned rows
  may use any ASCII `[A-Za-z0-9_]+` ID. For an anonymous unowned row, assign a
  unique ID outside the creation grammar, such as `0_unowned_1`. Use baseline
  `unmanaged_ids` only to reserve names of other sections, not to stand in for
  records that could collide. Use `owned: true` only for sections you already
  manage. Matching unowned rows and reserved IDs are never adopted.
- Only owned rows can be updated or removed. Put IDs in desired `delete`
  explicitly to request removal. Omitted rows remain, and an already absent
  deletion is not counted. A section's UCI type or reservation MAC cannot be
  changed at the same ID. The plan checks the complete projected cohort for
  collisions, including retained unowned rows. `unchanged` counts only
  requested records that already match owned baseline records.
