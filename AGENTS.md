# Agent instructions

Read [project scope](README.md#scope) before making changes. Use `homelab-ops`
as an engineering reference only. Do not copy its infrastructure.

## Follow the roadmap workflow

- Read ignored `docs/superpowers/STATE.md` first. Follow its pointer if the
  authoritative state lives in another checkout. Then read `ROADMAP.md`
  beside that state. Start with the first open workstream unless the owner
  requests another one.
- If local state or roadmap is absent, ask the owner for the active scope.
  Do not reconstruct installation progress from public documentation.
- Run each workstream as: local design spec under `docs/superpowers/specs/`,
  owner approval, implementation plan under `docs/superpowers/plans/`, then
  one short PR per public plan slice. Keep the operational roadmap, specs,
  plans, state, and installation findings out of Git.
- Update `STATE.md` at every phase transition. Mark roadmap items complete
  only after recorded verification, never from mock tests alone.

## Work in small changes

- Start each change from `main` after its prerequisites merge. Keep behavior,
  tests, and documentation together.
- Prefer upstream tools and native OpenWrt features. Use pinned dependencies
  only when a change needs them. Don't add custom Bash scripts.
- Keep default verification offline. Report the checks you ran and what they
  prove. Don't treat local tests as hardware qualification.
- Use concise English and relative links in docs. Use conventional commits:
  `type(scope): summary`, in the imperative and under 72 characters.

## Protect data

- Treat everything committed to Git as public. Use synthetic fixtures. Keep
  real configuration, credentials, backups, and private recovery tools out of
  Git. Store local inputs under ignored `private/`.
- Don't print secret values or raw backup contents. Before committing, inspect
  the exact staged paths and content for private data. Before pushing, review
  every outgoing commit.

## Ask before remote operations

- Get explicit owner approval before any router contact, Attended Sysupgrade
  build request, push, or GitHub change.
- Require an explicit, validated host target for router contact. Verify its
  SSH host key out of band. Back up the device before any approved mutation.
- Get separate approval before applying configuration, flashing, upgrading,
  rebooting, or changing the network. Don't automate those operations as part
  of local verification.
