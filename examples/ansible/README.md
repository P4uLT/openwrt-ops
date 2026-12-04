# Synthetic Ansible inventory

[Inventory](inventory.yml) defines one fictitious host, `fixture`, with a
local connection. It has no endpoint or credentials. The
[offline controller check](../../ansible/README.md) selects this file by
path. The canary adds encrypted variables only to a temporary copy. This
example is not a deployment inventory.

Keep real inventories and configuration outside this example, under
ignored `private/ansible/`.
