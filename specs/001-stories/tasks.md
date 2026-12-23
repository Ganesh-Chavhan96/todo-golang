# Tasks: stories and Gherkin features

**Input**: [spec.md](./spec.md), [plan.md](./plan.md), [research.md](./research.md), [data-model.md](./data-model.md), [contracts](./contracts/README.md)

**Tests**: required by the constitution. Here they are parse, lint, traceability and glossary checks.

## Phase 1: setup

- [x] T001 Create `docs/stories/README.md` with conventions and tags
- [x] T002 Define the step glossary in `docs/stories/README.md`

## Phase 2: user story 1, accounts and sessions (P1)

- [x] T003 [US1] Write US-01 to US-06 in `docs/stories/auth.md`
- [x] T004 [US1] Write `test/e2e/features/us01_*.feature` to `us06_*.feature`

## Phase 3: user story 2, projects and access (P1)

- [x] T005 [US2] Write US-07 to US-10 in `docs/stories/projects.md`
- [x] T006 [US2] Write `test/e2e/features/us07_*.feature` to `us10_*.feature`

## Phase 4: user story 3, board, todos and subtasks (P1)

- [x] T007 [P] [US3] Write US-16 to US-20 in `docs/stories/todos.md`
- [x] T008 [US3] Write `test/e2e/features/us16_*.feature` to `us20_*.feature`

## Phase 5: user story 4, invitations and members (P2)

- [x] T009 [US4] Write US-11 to US-15 in `docs/stories/projects.md`
- [x] T010 [US4] Write `test/e2e/features/us11_*.feature` to `us15_*.feature`

## Phase 6: user story 5, trash (P2)

- [x] T011 [P] [US5] Write US-21 to US-24 in `docs/stories/trash.md`
- [x] T012 [US5] Write `test/e2e/features/us21_*.feature` to `us24_*.feature`

## Phase 7: user story 6, activity and protection (P3)

- [x] T013 [P] [US6] Write US-25 to US-27 in `docs/stories/platform.md`
- [x] T014 [US6] Write `test/e2e/features/us25_*.feature` to `us27_*.feature`

## Phase 8: checks

- [x] T015 Parse and lint every file in `test/e2e/features/`
- [x] T016 Check traceability and glossary coverage, and fill the table in `docs/stories/README.md`

## Dependencies

T001 and T002 come first, and T015 and T016 come last. The story phases are independent, but `docs/stories/projects.md` is shared by phases 3 and 5.
