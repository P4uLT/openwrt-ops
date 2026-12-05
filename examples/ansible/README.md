# Synthetic Ansible and migration inputs

[Inventory](inventory.yml) defines one fictitious host, `fixture`, with a
local connection. It has no endpoint or credentials. The
[offline controller check](../../ansible/README.md) selects this file by
path. The canary adds encrypted variables only to a temporary copy. This
example is not a deployment inventory.

Use the [synthetic backup](synthetic-backup.tar.gz) to [generate a template,
assign an ID, import a reservation, and preview the plan](../../docs/runbooks/migrate-openwrt-records.md#try-the-workflow-with-the-synthetic-backup).
The archive contains only a synthetic DHCP configuration with a reservation
and two local DNS records.

[Desired records](desired.json) and the [empty baseline](baseline.json)
show one new static DHCPv4 reservation with local DNS publication. These
files are inputs to the CLI, not to the Ansible inventory. Run the synthetic
plan in the [migration runbook](../../docs/runbooks/migrate-openwrt-records.md#plan-against-a-reviewed-baseline).
Add `--output NEW_FILE` (or `-o NEW_FILE`) to save the typed delta.

Keep real inventories and configuration outside this example, under
ignored `private/ansible/`.
