# Agent Instructions

dompdf-go is a Go port of dompdf 3.1.6. [PLAN.md](PLAN.md) holds the goals, the approach and algorithms, and the milestone checklist.

## Picking up work

1. Read PLAN.md and find, in its Checklist, the first unchecked task. Earlier milestones come first, as later ones depend on them; tasks inside a milestone can be done in any order.
2. Read the PHP source it ports (`reference/vendor/dompdf/...`) before writing Go. Port behaviour, not just intent: same arithmetic order, same rounding, same fallbacks for invalid input, same bugs.
3. Add or update fixtures for the task, and run the parity harness on them.
4. Tick the task in PLAN.md as soon as it's done, with the date and a short note. Tick the milestone when its done condition holds. Leave a note under an unfinished task if you stop midway (what works, what's next).
5. Record anything that differs from dompdf on purpose in PLAN.md under Known deviations. Update the Approach section when a design decision changes.

## Environment

- Go 1.27.4. If `go` isn't on the PATH of the shell, add its folder first.
- PHP 8.3 CLI on Windows, with Composer; the PHP reference lives in `reference/` and is installed with `composer install` there.
- Rasterising for the backstop check needs pdftoppm (Poppler), on this machine or on the host in `DOMPDF_GO_RASTER_SSH`, which is reached over ssh.
- Benchmarks: run on Windows, not the VM, whose timings swing ±10%. Use medians of 21 warm runs.

## Code

- Packages mirror dompdf's areas; each package doc comment names the PHP files it ports.
- Keep PHP names recognisable (`LineBox`, `Cellmap`, `getFontHeight` → `FontHeight`), so a reader can go from Go to PHP and back.
- Performance comes from data layout (see Algorithms in PLAN.md), never from changing results. When an optimisation changes output, it's a parity bug.
- Third-party Go modules: standard library and `golang.org/x/...` first. Anything else needs a note in PLAN.md with the reason. `github.com/boxesandglue/svgreader` is the only one.
- Format with `gofmt`; `go vet ./...` and `go test ./...` must pass before ticking a task.
- Format the PHP client (`php/` and `scripts/`) with PHP CS Fixer. The client targets PHP 8.3 and Laravel 13 or newer.
- Don't write PHP-side changes into the consuming app from here.

## Git

Commit each finished item (a milestone, or one item of a large milestone) on master once it is ticked in PLAN.md, with its work and its ticks. Subject in the imperative mood, without a milestone prefix ("Add the PDF writer"); body: a short explanation of what changed and why, then a `Milestone: M<n> (<title>)` line. Leave unfinished work of the next item out of it. Never push unless the user asks.
