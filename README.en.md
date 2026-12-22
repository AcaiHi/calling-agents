# calling-agents: Dispatch Other Coding Agent CLIs Safely and Cleanly

[![CI](https://github.com/AcaiHi/calling-agents/actions/workflows/ci.yml/badge.svg)](https://github.com/AcaiHi/calling-agents/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/AcaiHi/calling-agents)](https://github.com/AcaiHi/calling-agents/releases)
[![Go](https://img.shields.io/badge/Go-1.24-00ADD8?logo=go&logoColor=white)](src/go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

[繁體中文](README.md) | **English**

Midway through a tough refactor or bug hunt, you often want a second pair of eyes: ask another model family to critique a diff, offload a 40 KB log cleanup to a cheaper model, or delegate a long-running implementation in the background without polluting your main context window.

Invoking `claude -p`, `agy -p`, or `codex exec` directly works once or twice, but breaks down fast in daily engineering: each CLI has different flags, Windows command lines blow up past 8,191 characters (`.cmd`/`.bat`) or 32 KB, two concurrent agents silently clobber files in the same workspace, 0-byte buffered logs hide whether a background run is alive, and interrupted jobs are painful to resume.

`calling-agents` is a **zero-dependency Go 1.24 CLI (`call-agent`)** and **cross-engine Agent Skill** built with the Unix philosophy: **one tiny cross-platform static binary handles flag translation, piped STDIN + long-prompt delivery, workspace mutexes, race-free heartbeats, and checkpoint resumes across Antigravity (`agy`), Claude Code (`claude`), and OpenAI Codex (`codex`).**

**Contents**: [What It Can Do](#what-it-can-do) · [How It Works](#how-it-works) · [Authorization Guardrails](#authorization-guardrails) · [Evidence-Driven Evolution & Benchmarks](#evidence-driven-evolution--benchmarks) · [CLI Quick Reference](#cli-quick-reference) · [Project Layout](#project-layout) · [Installation](#installation) · [Changelog](CHANGELOG.md)

---

## What It Can Do

| Goal | Ask your agent naturally |
|---|---|
| Independent second opinion | "Ask Claude if this concurrent cache design has any race conditions." |
| Pipe a diff for strict review | "Pipe this diff to Claude or Codex and list the top bugs." |
| Red-team adversarial testing | "Have Claude write 5 destructive edge-case tests to break this parser." |
| Cost-routed log processing | "Route this 40 KB error log to a fast model via agy and return clean JSON." |
| Long background execution | "Run this refactor in the background via `-p`, tagged `refactor-auth`, with no timeout." |
| Resume an interrupted job | "Check the status of `refactor-auth` and resume from where it stopped." |

---

## How It Works

Following the Unix philosophy (**"Do one thing and do it well"**), deterministic plumbing lives in a single zero-dependency Go binary while vendor CLI mappings stay declarative in `references/adapters.json` and high-level multi-agent workflows stay modular in `examples/collab-*.md`:

![calling-agents Cross-Engine Dispatch and Lifecycle Workflow](docs/diagrams/architecture-en.png)

> Diagram compiled from declarative YAML using the `actflow` Go UML renderer ([Vector SVG](docs/diagrams/architecture-en.svg) · [YAML Spec](docs/diagrams/architecture-en.yaml)).

### Production Pitfalls Handled Automatically
- **Lossless STDIN + `-prompt` merging**: Running `cat diff.txt | call-agent -target claude -prompt "Review this"` merges both the instruction and full piped input before choosing delivery mode—never silently dropping STDIN.
- **Automatic Windows command-line overflow protection**: When the combined prompt exceeds 8 KB (or the resolved binary is a `.cmd`/`.bat` wrapper), `claude` and `codex` automatically switch to child STDIN while `agy` writes a temporary prompt file with `--add-dir` and deletes it cleanly on exit.
- **Partitioned registry & sub-millisecond workspace mutex**: Active runs live in `active/`; finished runs move to `history/` with prompts truncated safely to 500 UTF-8 runes and automatic retention of the latest 200 records. `checkCollision()` scans only `active/`, keeping startup checks at **~80 microseconds** even with 5,000 historical runs.
- **Race-free heartbeats & cross-platform process trees**: A 15-second heartbeat loop guarded by `sync.Mutex` + `sync.WaitGroup` writes atomic updates without racing final status writes. `kill` terminates full process trees on both Windows (`taskkill /F /T`) and Unix (process-group `SIGKILL`).

---

## Authorization Guardrails

- **Explicit user request (execute directly)**: When you explicitly ask to invoke another CLI ("ask Claude", "run via `-p`", "have Codex review"), the agent executes immediately without nagging for redundant confirmation.
- **Proactive agent proposal (ask first)**: If the agent initiates a second opinion on its own, it must explain the target CLI, model, working directory, and prompt summary and wait for your approval.
- **Read-only inspection**: `list`, `--version`, and `--help` never invoke a model and require no confirmation.

---

## Evidence-Driven Evolution & Benchmarks

This tool was hardened using **6,356 recorded production runs (38.49 MB)** (`agy`: 6,090, `claude`: 263, `codex`: 3; max prompt 170 KB; 406 runs > 8 KB) and 89 real-world transcripts. See [CHANGELOG.md](CHANGELOG.md) for the full history.

Every `v1.2.0` improvement is backed by Red -> Green regression tests (`src/main_test.go`), reproducible Go benchmarks (`src/bench_test.go`), and recorded evaluations ([evals/eval-record.json](evals/eval-record.json)):

| Metric | v1.0.0 (Baseline) | v1.2.0 (Hardened) | Improvement |
|---|---|---|---|
| Startup collision check (5,000 history records) | Full scan of all history JSONs (~38.5 MB) | **80.3 us/op** (`active/` only) | **O(N) -> O(active)** |
| `cat file \| call-agent -prompt` piped input | Silently dropped STDIN | **100% merged + auto long-prompt routing** | Eliminated P0 data loss |
| Unit & subprocess test coverage (`-race`) | 12.6% (5 tests) | **71.3%** (16 tests incl. real subprocesses) | **+58.7 pp** |
| Cross-platform support | Windows-only (Linux/macOS failed build) | **Windows / macOS / Linux (4 targets)** | Full portability |
| Default timeout resilience | 180s (109 timeouts; 16.7% on Claude) | **600s + `-timeout 0` unlimited mode** | Eliminated premature kills |

### Microbenchmarks (Intel Core i7-14700F, Windows amd64, Go 1.24)

```text
BenchmarkCheckCollision_5000History-28        13750       80305 ns/op      6232 B/op    46 allocs/op
BenchmarkChoosePromptDeliveryAndArgs-28    55858119       22.65 ns/op        16 B/op     1 allocs/op
BenchmarkCombinePromptAndStdin_64KB-28       166461        8011 ns/op   8313.47 MB/s     1 alloc/op
```

---

## CLI Quick Reference

```bash
# Basic non-interactive call
call-agent -target claude -prompt "Analyze the time complexity of this function"

# Pipe a large diff alongside an instruction (auto-routed past 8 KB)
git diff main | call-agent -target claude -tag "pr-review" -prompt "Find logic bugs and race conditions"

# Custom workspace, tag, and unlimited timeout for long tasks
call-agent -target agy -tag "refactor-auth" -cwd "/path/to/project" -timeout 0 -prompt "Refactor auth module"

# Inspect tasks, resume from checkpoint (claude binds a per-tag session_id UUID), kill process tree, prune history
call-agent list
call-agent resume -tag "refactor-auth"
call-agent kill -tag "refactor-auth"
call-agent prune -keep 200
call-agent --version
```

Task registry files default to `os.UserCacheDir()/call-agent/runs`. Set `CALL_AGENT_RUNS_DIR=/custom/runs` to override the registry directory directly (or `CALL_AGENT_HOME=/custom/dir` for `$CALL_AGENT_HOME/runs/`).

---

## Project Layout

```text
calling-agents/
├── SKILL.md                  Agent skill contract, consent rules, PATH CLI contract & flag table
├── README.md                 Traditional Chinese documentation
├── README.en.md              English documentation (this file)
├── CHANGELOG.md              Release history and forensic rationale
├── LICENSE                   MIT License
├── docs/diagrams/            Bilingual UML diagrams compiled by actflow (YAML / SVG / 2x PNG)
├── references/
│   ├── adapters.json         Declarative CLI flag adapter table
│   └── cli-cheatsheet.md     Native flags, delivery rules, registry lifecycle & exit codes
├── examples/                 Modular collaboration recipes (review, routing, red-team, handoff)
├── evals/                    Evaluation suite and recorded eval results
└── src/
    ├── go.mod                Zero-dependency Go 1.24 module
    ├── main.go               Core CLI, STDIN merge, active/history registry & heartbeat
    ├── proc_windows.go       Windows process liveness & taskkill tree cleanup
    ├── proc_unix.go          Linux / macOS process liveness & process-group cleanup
    ├── main_test.go          16 unit & real-subprocess tests (71.3% coverage under -race)
    └── bench_test.go         Collision, delivery routing & 64 KB pipe benchmarks
```

---

## Installation

### Option 1: Prebuilt Binary on `PATH` (Recommended)

1. Download the prebuilt binary for your OS/architecture (`windows-amd64`, `darwin-arm64`, `darwin-amd64`, `linux-amd64`) from [GitHub Releases](https://github.com/AcaiHi/calling-agents/releases), rename it to `call-agent` (`call-agent.exe` on Windows), place it in a directory on your `PATH` (such as `~/.local/bin` on macOS/Linux or `%USERPROFILE%\bin` on Windows), and verify with `call-agent --version`.
2. Clone the skill into your agent skills directory:
   ```bash
   git clone https://github.com/AcaiHi/calling-agents.git ~/.claude/skills/calling-agents
   ```

### Option 2: Build from Source into `PATH`

Requires Go 1.24+ with zero external dependencies:

```bash
git clone https://github.com/AcaiHi/calling-agents.git ~/.claude/skills/calling-agents
cd ~/.claude/skills/calling-agents/src

# Build directly into $(go env GOPATH)/bin (ensure it is on your PATH)
go build -ldflags "-s -w -X main.version=v1.3.0" -o "$(go env GOPATH)/bin/call-agent" .
# Windows PowerShell:
# go build -ldflags "-s -w -X main.version=v1.3.0" -o "$(go env GOPATH)\bin\call-agent.exe" .
```

Ensure at least one target CLI (`claude`, `agy`, or `codex`) is installed and authenticated, open a fresh agent session, and ask "Ask Claude to review this design for blind spots."
