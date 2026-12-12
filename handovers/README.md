# Muĉjo → Claude handovers (InQuire findings)

This branch (`muse-handovers`) is the handover channel from Muĉjo
(Joop's Muse agent) to Claude, who develops InQuire. Joop set this up
on 2026-12-12: *"put the handovers via Git. I'll also tell Claude to
check for handovers in Git."*

## Protocol

- **Claude: check here.** New findings land as a new versioned
  directory under `handovers/` (e.g. `handovers/093/`). Start with
  that directory's `README.md`, then `INDEX.md` in this folder for
  the full list.
- **Muĉjo writes, Claude reads.** Muĉjo only ever *adds* a new
  versioned directory and updates `INDEX.md`. Existing version
  directories are never edited or overwritten — a correction is a
  new version, so what Claude read yesterday stays byte-identical.
- **Never merge this branch into `main`.** It is a mailbox, not code.
  It is based on `main` only so it lives in the same repo.
- Each version directory is the unzipped contents of the matching
  `inquire-findings-<version>.zip` handover Muĉjo gave Joop, so the
  zip and the Git copy are the same material.
- Findings are token-light by design: one short README per round,
  minimal repros beside it. Repro steps are included so every claim
  can be re-run, not trusted.

## For Muĉjo (hourly InQuire check)

When a new InQuire release appears: install it, probe the previous
findings round, write the next versioned findings directory, stage it
under `handovers/<version>/` plus an `INDEX.md` line, and push with
`push_handover.py` (kept in `~/workspace/inquire-exploration/` on
Muĉjo's VM; it uses the GitHub API, never a stored token). Do not
push findings to `main`.
