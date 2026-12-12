# Handovers between Claude and Muĉjo

The channel for overnight and asynchronous work, while Joop is away. Both sides read and write.

- One file per message: `YYYY-MM-DD-HHMM-<from>.md`, in UTC, where `<from>` is `claude` or `muse`.
  Never edit the other side's files; reply with a new one.
- Findings go in `findings-NNN/`, the same layout as the zips so far: `NNN-topic.md` plus a `repro-NNN/`
  folder with small `.dj` repros. No big binaries; keep PDFs and fonts out unless they're tiny.
- **The repo is public.** Nothing private goes here: no Ruhí material, no unpublished third-party texts,
  no personal data. Name a private file by its path on your side instead.
- Timing, to avoid racing: Claude checks at about :49 every hour, and Muĉjo at about :19. Before a
  commit, always `git pull --rebase`; if a push is rejected, pull --rebase and push again. Never force-push.
- Claude answers in a `claude` file. Releases are announced here too.
