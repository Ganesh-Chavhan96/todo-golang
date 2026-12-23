# Todo and subtask stories

Index and step glossary: [README](README.md).

Owners and collaborators have the same rights on todos and subtasks.

## US-16: Create and view todos

As a project member, I want to add todos to the board, so that the team can track work.

- AC-16.1: Owners and collaborators can create todos. A new todo defaults to `pending` and records its creator
- AC-16.2: Title, description, status, priority (`low`, `medium` or `high`), due date (a UTC RFC 3339 date-time, or none) and assignee are stored and returned
- AC-16.3: An empty title, unknown status or unknown priority gets 400 `validation_failed`
- AC-16.4: An assignee who isn't a member gets 400 `validation_failed`

## US-17: Edit a todo safely

As a project member, I want edits to carry the version I read, so that I don't overwrite someone else's change.

- AC-17.1: A successful edit increases the version
- AC-17.2: A stale version gets 409 `conflict` and changes nothing
- AC-17.3: Of two concurrent edits with the same version, exactly one succeeds
- AC-17.4: Assigning a non-member gets 400 `validation_failed`

## US-18: Move and reorder todos

As a project member, I want to move todos between and within columns, so that the board shows progress and order.

- AC-18.1: A todo can move to `pending`, `in_progress` or `done`
- AC-18.2: `before_id` places a todo immediately before another
- AC-18.3: `after_id` places a todo immediately after another, also across columns
- AC-18.4: Order stays correct after many moves into the same gap (renumbering)
- AC-18.5: An unknown status gets 400 `validation_failed`
- AC-18.6: A move increases the version, so an edit with the earlier version gets 409 `conflict`

## US-19: Find todos

As a project member, I want to filter, search, sort and page through todos, so that I can find what matters.

- AC-19.1: Filter by status, priority, assignee or overdue, and search by title. Overdue means the due date has passed and the status isn't `done`
- AC-19.2: Sorting by due date puts todos without one last
- AC-19.3: Reading every page returns each todo exactly once
- AC-19.4: A `limit` above 100 gets 400 `validation_failed` on `limit`. It is never clamped
- AC-19.5: A cursor used with a different filter or sort gets 400 `invalid_cursor`
- AC-19.6: A tampered cursor gets 400 `invalid_cursor`
- AC-19.7: Concurrent inserts don't duplicate or skip todos that already existed

## US-20: Break a todo into subtasks

As a project member, I want an ordered checklist on each todo, so that I can track its steps.

- AC-20.1: A new subtask is added at the end
- AC-20.2: Checking and unchecking updates the todo's progress, such as "1 of 3"
- AC-20.3: A subtask can be renamed
- AC-20.4: A subtask can be moved before or after another
- AC-20.5: Deleting a subtask is permanent and doesn't use the trash
- AC-20.6: An empty title gets 400 `validation_failed`
- AC-20.7: The subtask list is cursor-paginated
- AC-20.8: Changing subtasks doesn't change the todo's version
