# Implementation plan: database schemas and initial migrations

**Branch**: `s1-4-schema` | **Date**: 2026-12-23 | **Spec**: [spec.md](spec.md)

## Summary

Write one DBML file and one goose migration per database, from [design §3](../../docs/design/phase2-design.md#3-data-model). A Python script checks the acceptance scenarios and the DBML–SQL parity.

## Technical context

**Language/Version**: SQL (SQLite 3.37 or later), DBML

**Primary dependencies**: goose 3.30, modernc.org/sqlite (both used from S2-1; no `go.mod` in this feature)

**Storage**: `auth.db` and `todo.db`

**Testing**: `validate.py` (standard library), the goose CLI and `dbml2sql`. See [quickstart.md](quickstart.md)

**Target platform**: Linux containers and Windows development

**Project type**: web services

**Constraints**: no CGO, no `PRAGMA` in migrations, no cross-database references

**Scale/Scope**: 9 tables

## Constitution check

| Principle | Result |
|---|---|
| 1. Spec first | Pass. DBML is the source, and the migrations are in the same PR |
| 2. Layering and layout | Pass. Each service owns its database. SQL stays under `store/` |
| 3. Error contract | Not affected |
| 4. Cursor pagination | Pass. Every list has a unique keyset index. No `OFFSET` |
| 5. Testing | Pass under constitution 1.1.0 (amendment approved by the user, 2026-12-23). These are developer-facing stories with no running service to test black-box, so `validate.py` checks the acceptance scenarios instead of Gherkin `.feature` files. Store integration tests come in S3-1 and S4-1 |
| 6. Security | Pass. Only password and token hashes are stored |
| 7. and 8. Operations and simplicity | Pass. No new runtime dependency |

The check is the same after design.

## Project structure

```text
docs/design/schema/{auth,todo}.dbml
internal/auth/store/migrations/00001_init.sql
internal/todo/store/migrations/00001_init.sql
specs/004-schema/
```

**Structure decision**: the layout in design §2. No `contracts/` directory, because the schemas are internal to each service.
