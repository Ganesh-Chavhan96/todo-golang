# Research

No unknowns needed outside research. Decisions come from the requirements and the design.

| Decision | Rationale | Alternatives considered |
|---|---|---|
| One feature file per story | Required by the constitution | One file per area |
| Success is "the request succeeds" | The design fixes error statuses but not success statuses, so `todo.yaml` and `auth.yaml` stay free to choose them | Asserting 200, 201 and 204 |
| Error scenarios assert status and code | Both are fixed by design §5 | Code only |
| Time and outages are Given steps | Black-box tests can't wait 30 days. The hooks are a harness need for S8 | Leaving expiry and the fail policy untested |
| Checks run from a temporary directory | The repo has no Node project | Adding `package.json` |
