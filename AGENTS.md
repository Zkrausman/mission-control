# Mission Control repository instructions

Mission Control is a read-only dashboard for explicitly supplied engineering evidence. Keep default loopback access, any existing owner-authorized private Tailscale Serve path, and explicit read-only inputs intact. No public exposure, new network or write paths, changes to private service configuration, or deployment without separate owner approval. Do not put credentials, private hostnames or paths, or unsanitized snapshots in commits, logs or PRs. Existing optional local sidecar and public metadata import workflows remain separate and opt-in.

- Use one implementation writer, preserve unrelated work, and keep the diff within the ticket's scope.
- Follow [ticket delivery](.agents/skills/ticket-delivery/SKILL.md): one fresh blind pass against the actual spec and patch, exact-source CI, and no self-approval, merge or deploy.
- Run focused checks and the applicable existing CI commands: Go race tests, build and vet; Node tests; and temporary local-deploy and private-service smoke fixtures. Run relevant frontend preview checks for preview changes. These are fixture checks, not evidence about an installed service.
- Do not silence a failing test, delete or rename tests, or add a dependency without documenting the exact approved exception. Do not weaken the private-input and read-only boundaries to make a test green.
