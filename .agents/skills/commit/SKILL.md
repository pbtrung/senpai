---
name: commit
description: Review, verify, and commit senpai changes when the user requests a Git commit.
---

# Commit changes

1. Inspect `git status --short --branch`, `git diff`, and `git diff --cached`.
   Review relevant untracked files and preserve any existing staging boundary.
2. For Go changes, run `make lint` from the repository root with the locally
   installed `golangci-lint`. Fix the causes of findings and rerun the check.
   Review the Go code against [the development guide](../../../doc/development.md).
3. Run `git diff --check` and `git diff --cached --check`. Stage the intended
   paths explicitly and review the staged diff. When the user asks for separate
   commits, group the changes by purpose and verify each staged diff in order.
4. Use an imperative subject and explain the reason for the change in the body
   when it adds context. Preserve hooks and signing. Report the resulting
   commits and checks. Push only when the user requests it.
