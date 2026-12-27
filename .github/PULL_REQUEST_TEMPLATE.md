## Summary / 变更摘要

<!-- Briefly explain what this PR changes and why. / 简要说明本次 PR 的改动内容与动机。 -->

## Linked Issue / 关联 Issue

<!-- e.g. Closes #123 / 例如：Closes #123 -->

## Key Changes / 主要改动

-

## Verification Evidence / 验证证据

- [ ] `just check` (`openapi-check`, `ai-native-parity`, `backend-size`, `sql-migrations`, `doc-links`, `golangci-lint`, `go test -race`, `frontend check:all`, `build`, `build-windows`)
- [ ] `just check-api-generated` (if `openapi/openapi.yaml` or `schemas/*.json` changed)
- [ ] Visual / runtime verification notes (if Studio UI or daemon behavior changed)

## Checklist / 提交检查清单

- [ ] Commit messages follow Conventional Commits release semantics (`feat` / `fix` / `perf` / `refactor` / `docs` / `test` / `chore` / `ci`)
- [ ] `backend/internal/webui/dist/index.html` placeholder is clean (no Vite hashed assets committed)
- [ ] Affected docs (`docs/**`, `AGENTS.md`, `README*.md`) are updated in the same PR
- [ ] No secrets, tokens, or private downstream game/repository names are exposed
