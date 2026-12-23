# Implementation plan: Todo service contract

**Branch**: `s1-3-todo-contract` | **Date**: 2026-12-23 | **Spec**: [spec.md](./spec.md)

## Summary

Write `api/openapi/todo.yaml`, the OpenAPI 3.0.3 contract of the todo service, from sections 3–5 of the [design](../../docs/design/phase2-design.md). No code.

## Technical context

**Language/version**: OpenAPI 3.0.3 (YAML)

**Primary dependencies**: Redocly CLI 2.98 for lint. oapi-codegen 2.9 later generates models from the file

**Storage**: N/A

**Testing**: Redocly lint and the [endpoint checklist](./checklists/endpoints.md)

**Target platform**: Todo service on `:8082`, behind Traefik

**Project type**: web service

**Performance goals**: N/A for the contract

**Constraints**: Cursor pagination only, one error shape, no Go code

**Scale/scope**: 32 API operations and 3 operational ones

## Constitution check

| Principle | Result |
|---|---|
| 1. Spec first | Pass. One 3.0.3 spec under `api/openapi/`, paths under `/api/v1` |
| 2. Layering and layout | N/A. No code |
| 3. Error contract | Pass. One `Error` schema, documented codes, non-members get 404 |
| 4. Cursor pagination | Pass. All 9 lists use `cursor` and `limit` (maximum 100) |
| 5. Testing | Pass. Lint and coverage checks. Gherkin is S1-1, and there is no behavior to unit test |
| 6. Security | Pass. Bearer JWT by default, and only `/healthz`, `/readyz` and `/metrics` are public |
| 7. Operations | Pass. Health and readiness endpoints, and `request_id` in errors |
| 8. Simplicity and scope | Pass. Nothing beyond design section 4 |

Rechecked after design: no changes.

## Project structure

### Documentation (this feature)

```text
specs/003-todo-contract/
├── spec.md
├── plan.md
├── research.md
├── data-model.md
├── quickstart.md
├── contracts/README.md
├── checklists/
└── tasks.md
```

### Source code (repository root)

```text
api/openapi/todo.yaml
```

**Structure decision**: The contract lives only in `api/openapi/`, which the constitution makes the source of truth.
