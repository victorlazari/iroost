# iroost implementation handoff

Resume on `phase5-mascots`. Finish and verify Phase 5 before starting the remaining Phase 4 work. The [session export](../../iroost-export.md) records the original requests. [AGENTS.md](../../AGENTS.md) describes the repository rules and test isolation requirements.

| Phase | Local checkpoint on December 6 | Outcome |
| --- | --- | --- |
| 0–2 | Released through v2.0.1 | Sidebar hotfix, Go panel, Go menus and prompts, and the sleeping Pokémon picture fix shipped. |
| 3 | `04925a2` on local `main` and `phase3-complete` | Single binary, guided setup, doctor, installer, and release packaging passed verification in a clean worktree. Publishing the release remains pending. |
| 5 | `f3e2c9c` on `phase5-mascots` | Seven packs of 50 characters, per-session picks, shuffle, text and sprite rendering, and the [interactive gallery](../mascots.html) are available. |
| 4 | `c05f9c6` on `phase5-mascots` | The browser remote warns that signing in gives full shell access. Session hooks and gateway identity remain open. |

## Phase 5 · finish the panel interactions

- [ ] In the picker, animate previews through working, waiting, idle, and reaction states. Exercise shuffle, a saved choice, and switching back to Pokémon through the actual panel.
- [ ] Support petting by clicking the mascot or pressing a documented key on a selected session. Provide a theme-specific reaction for every pack and Pokémon. Keep row navigation responsive and avoid spawning a process per interaction.
- [ ] Connect finished-task, merged-PR, and failed-test events to reactions wherever a reliable event source exists. Verify that repeated polls and panel restarts do not count the same event twice. Wire the existing pet and task counters to milestone displays, including the crown at 50 finished tasks.
- [ ] Verify working animation, progressively stronger waiting cues with a calm upper limit, and sleeping art for offline machines. Respect motion-off settings. Exercise optional pointer tracking on terminals that report it.
- [ ] Check text, half-block, and Kitty output, including image IDs above 255. Test an external pack, session persistence, picker previews, and the gallery’s filters, state switch, theme switch, and click reactions.

Start with `internal/mascots` for manifest loading, rendering, and persistence. Trace panel behavior through `internal/legacy/pets.go`, `internal/panel/pokemon.go`, and `internal/render`. A store or renderer method alone does not demonstrate that an interaction works from the panel.

## Phase 4 · session state and gateway identity

- [ ] Wire Claude Code Stop, Notification, and UserPromptSubmit hooks into the relevant start and run paths. Read the tmux session option `@iroost_state` in the existing list-sessions scan. Preserve screen-based detection for older sessions and agents without hooks.
- [ ] Move the remote gateway to a tsnet listener and derive the login from the connection using WhoIs. Update the remote lifecycle, doctor checks, and documentation for the new listener. Cover allowlisted and denied identities, lookup failures, and the treatment of caller-supplied identity headers.
- [ ] Exercise remote on, status, and off, plus authentication, session expiry, and shutdown. Preserve the full-shell warning.

## Verification and release

Use [.github/workflows/test.yml](../../.github/workflows/test.yml) for the exact command sequence. It covers Go vet and race tests, shell compatibility, bootstrap, shim and cross-platform release packaging, CLI and collector behavior, stale state, freeze recovery, and the real-terminal panel test. Use temporary homes and isolated tmux servers as required by AGENTS.md.

Check local and remote branch tips before publishing. At this checkpoint Phase 3 was merged locally and verified. Confirm pull-request CI, the release tag and downloadable assets when publishing, and Homebrew tap availability if advertising a live formula.
