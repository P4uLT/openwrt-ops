# Synthetic Ansible and migration inputs

Use these files for local controller checks and offline migration examples.
They contain no real inventory, keys, or backups. Keep deployment inputs
outside this directory, under ignored `private/ansible/`.

| File | Consumer and purpose |
| --- | --- |
| [`README.md`](README.md) | This file index. No task reads it. |
| [`inventory.yml`](inventory.yml) | The [controller checks](../../ansible/README.md#check-tasks) and lab lint use the single local host `fixture`. It has no endpoint or credentials. The canary adds encrypted variables only to a temporary copy. |
| [`desired.json`](desired.json) | `migration plan --desired` reads one static DHCPv4 reservation with local DNS publication. |
| [`baseline.json`](baseline.json) | `migration plan --baseline` reads an empty baseline with the same DNS suffix, `fixture.test`. |
| [`synthetic-backup.tar.gz`](synthetic-backup.tar.gz) | The [migration walkthrough](../../docs/runbooks/migrate-openwrt-records.md#try-the-workflow-with-the-synthetic-backup) uses this DHCP-only archive with `backup audit`, `migration template --backup`, and `migration import --backup`. |

For a plan without importing, use the [authored fixture command](../../docs/runbooks/migrate-openwrt-records.md#try-the-workflow-with-the-synthetic-backup).
Neither JSON file is Ansible inventory. The archive is not the separate
fixture used by root `task backup:audit`.

The [Molecule lab](lab/README.md) uses its own synthetic inputs and a
generated Podman inventory. It accepts no deployment inventory or backup.
