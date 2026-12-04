---
name: identity-separation
description: Use when a reusable OpenWrt command, Taskfile, test, example, or doc assumes a particular router, board, manifest, hostname, package list, or partition size, or when separating public repository data from personal deployment evidence.
---

# Identity separation

A reusable workflow must not assume the operator's installation. Another operator should only need to change the inputs. A clearly labeled example can describe a specific board without becoming a default.

| Layer | Keep here |
| --- | --- |
| CLI, reusable tasks, and public guides | Explicit inputs, neutral names, and actual supported formats. Keep intentional support limits visible. |
| `examples/` | Labeled public worked examples with upstream facts and example values. The offline gate may select an example explicitly. |
| Tests | Synthetic requests, identifiers, responses, and images. |
| Ignored `private/` | Real manifests, backups, build receipts, artifacts, deployment paths, and qualification findings. |

Before editing, classify each value. If changing installations would require editing a reusable command or task, make the value an explicit input. If the code itself rejects other targets, a neutral description does not remove that limit. Keep the limit in the reference until behavior and tests change.

For example, `firmware:validate` receives `MANIFEST`. The `verify` task chooses the public fixture. The Pi 4 example owns its board and size; it does not speak for another device. Use `docs-editor` to update the procedure and reference together.

Check the tracked diff for deployment data. Run relevant synthetic checks and the offline gate. Do not copy real values into examples or run live ASU or device operations to verify prose. Follow `AGENTS.md` for authorization.
