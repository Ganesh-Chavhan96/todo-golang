# Tasks: Todo service contract

**Input**: Design documents from `specs/003-todo-contract/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/

**Tests**: There is no behavior to unit test, so the tests are contract checks. Gherkin features are S1-1.

## Phase 1: Setup

- [x] T001 Create `api/openapi/todo.yaml` with info, security and tags

## Phase 2: Foundational

- [x] T002 Add shared parameters, headers, responses, the error schema and cursor pages in `api/openapi/todo.yaml`, using `data-model.md` for `Error`

## Phase 3: User story 1, board (P1)

**Goal**: Todo and subtask operations. **Independent test**: the Todos and Subtasks rows of `checklists/endpoints.md`.

- [x] T003 [US1] Add todo paths, filters, sort and move in `api/openapi/todo.yaml`, using `data-model.md` for `Todo`
- [x] T004 [US1] Add subtask paths and move in `api/openapi/todo.yaml`, using `data-model.md` for `Subtask`

## Phase 4: User story 2, projects and sharing (P2)

**Goal**: Projects, members and invitations. **Independent test**: their rows in `checklists/endpoints.md`.

- [x] T005 [US2] Add project and member paths in `api/openapi/todo.yaml`, using `data-model.md` for `Project` and `Member`
- [x] T006 [US2] Add invitation paths in `api/openapi/todo.yaml`, using `data-model.md` for `Invitation`

## Phase 5: User story 3, trash and activity (P3)

**Goal**: Trash and activity feed. **Independent test**: their rows in `checklists/endpoints.md`.

- [x] T007 [US3] Add trash paths in `api/openapi/todo.yaml`, using `data-model.md` for `TrashedProject` and `TrashedTodo`
- [x] T008 [US3] Add the activity path in `api/openapi/todo.yaml`, using `data-model.md` for `ActivityEvent`

## Phase 6: User story 4, operations (P3)

**Goal**: Public health and metrics. **Independent test**: the Operations rows of `checklists/endpoints.md`.

- [x] T009 [US4] Add `/healthz`, `/readyz` and `/metrics` in `api/openapi/todo.yaml`

## Phase 7: Checks

- [x] T010 Run Redocly lint on `api/openapi/todo.yaml` as in `quickstart.md`
- [x] T011 Write `specs/003-todo-contract/checklists/endpoints.md`
- [x] T012 Confirm there is no offset or page-number parameter in `api/openapi/todo.yaml`

## Dependencies and order

T001 and T002 come first. T003–T009 edit one file, so they run in order. T010–T012 come last.
