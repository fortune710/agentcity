## Summary

<!-- What does this PR do? Link the Linear issue. -->

- **Issue:** `DEF-XXX` / `NEW-<phase>.<nn>`
- **Merge order:** `[P<phase> <n>/<total>]` (or `[P<phase> any]` for unordered side PRs)
- **Parent PR:** `#<number>` or `none` (targets `main`)
- **Stack base:** `<parent-branch>`
- **Next in stack:** `<child-branch or none>`

## Test evidence

- [ ] TDD Red → Green → Refactor completed (tests written first, verified failing, then passing).
- [ ] `go test -race ./...` and/or `vitest run` pass locally; new edge cases covered.
- [ ] All required CI checks are green and every CodeRabbit comment is resolved or answered.
- [ ] Diff is ≤ 400 net prod LOC (or split into a stack) and scoped to one Linear issue/slice.
- [ ] No secrets, tokens, `.agentcity/state.json`, or untracked artifacts committed.
- [ ] Core plan invariants preserved (no git required, docs/binaries skipped, `city.json` stores layout/IDs/overrides only, no voxel theme).

## Proof it works

<!-- Required on every PR. Embed /opt/cursor/artifacts/ paths. -->

- [ ] Screenshots showing the change working
- [ ] Short video recording of the change working
- [ ] CLI PRs: terminal transcript (commands + output) **and** terminal screenshot/recording
- [ ] Renderer PRs: browser screenshots + WebGL 2.0 (`?renderer=webgl2`) demo-fixture recording

```text
# paste real CLI transcript here when applicable
```

![screenshot](/opt/cursor/artifacts/REPLACE.png)
<video src="/opt/cursor/artifacts/REPLACE.mp4"></video>

## Notes

<!-- Optional: deviations, follow-ups -->
