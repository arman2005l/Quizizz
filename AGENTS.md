# Agent working rules (read this first, it replaces re-reading everything)

## How to work
- Work autonomously until the ENTIRE task checklist is done. Do NOT stop to give progress reports and do NOT ask for permission to continue. Only stop when everything is implemented and `make test` + frontend check/build pass, or when you hit a real blocker (then explain it).
- Do NOT `cat` whole files or dump big outputs. Use `rg` to locate things and read only the needed line ranges. SPEC.md: read only the sections relevant to the task.
- Make small, incremental edits and run tests after each backend chunk (`go test ./...`), and `npm run check` / build for frontend chunks.
- Don't rewrite or refactor existing working code beyond what the task needs. Don't touch migrations that already exist; add new ones.

## Project map
- Go backend: cmd/server, internal/{http,service,store,auth,config}, migrations/, sqlc queries in internal/store/queries (regenerate with sqlc).
- Frontend: web/ (Svelte + Vite). Strings in the locale files (fa + en). Use design tokens (CSS variables), logical CSS properties.
- Commands: make dev, make test, make migrate, make build.
- Full product spec: SPEC.md. Phases 1 to 4 are done (scaffold/auth, quizzes/exams/projector, student flow, scoring/results).

## Final answer format
At the end give: what was implemented, files changed, how to test by hand, and decisions not covered by SPEC.md. Keep it short.
