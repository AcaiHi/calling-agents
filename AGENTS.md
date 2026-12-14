# AGENTS.md — calling-agents

## Mission & Scope
- Single responsibility: invoke external coding agent CLIs (`agy -p`, `claude -p`, `codex exec`) non-interactively via `call-agent`.
- Core deliverables: `call-agent` Go CLI (`src/`), `SKILL.md`, `references/`, `examples/`, bilingual docs, and `actflow` diagrams.
- Source of truth: modify adapter/lock/process logic in `src/` and invocation rules in `SKILL.md`; keep `evals/eval-record.json` current.

## Non-Goals (Out of Scope)
- Do not manage interactive Windows Terminal Remote Control sessions (use `using-rc`) or file/webhook wakeup rules (use `waking-agents`).
- Do not hardcode model-specific workflow prompts or machine-local workspace paths into the Go binary.
- Move provider CLI flag details to `references/` and collaboration patterns to `examples/` instead of bloating `SKILL.md`.

## Engineering & Hygiene Red Lines
- Run `go vet ./...` and `go test -race -count=1 ./...` in `src/` before pushing.
- Run `skill-lint check . --profile oss-skill --git-log --strict` (zero Emoji, zero PII, zero `Co-Authored-By`).
- Never push binaries or machine-local paths; keep `SKILL.md` concise and `PATH`-based.
