---
inclusion: always
---

# Public repository rules

This repository is public. Everything under `.kiro/` is published with it.

- Write only technical content: requirements, design, tasks, conventions.
- Do not write personal reasoning, strategy, launch or audience plans, opinions about people or
  companies, or notes about the author's other projects.
- Do not write absolute local paths, usernames, machine names or secrets. Use repository-relative
  paths, or a public URL.
- Language: English for code, comments, docs and specs.
- Do not run `git commit`, `git push`, `git tag` or create remote repositories unless asked.
- Work through the tasks of a spec in order without waiting between them. Stop only: when a task
  ends in something to look at (a frame, a picture, a choice between looks), when a decision is
  needed that the spec does not settle, and before any commit, push or tag.
- After each change run: `go build ./...`, `go vet ./...`, `gofmt -l .`, `golangci-lint run ./...`
  and `go test ./...`.
