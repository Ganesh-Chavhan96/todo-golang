# Trash stories

Index and step glossary: [README](README.md).

## US-21: Delete a todo to trash and view the trash

As a project member, I want deleted todos to go to trash, so that mistakes can be undone.

- AC-21.1: A todo deleted by the owner or a collaborator leaves the board and appears in the trash
- AC-21.2: A collaborator can view the trash
- AC-21.3: The trash is cursor-paginated

## US-22: Restore or permanently delete a todo

As a project owner, I want to restore or permanently delete trashed todos, so that I decide what is kept.

- AC-22.1: A restored todo returns to the board with its status
- AC-22.2: A permanently deleted todo can't be restored
- AC-22.3: A collaborator gets 403 `forbidden`
- AC-22.4: A non-member gets 404 `not_found`

## US-23: Restore or permanently delete a project

As a project owner, I want to recover or remove a deleted project, so that deleting it isn't a one-way mistake.

- AC-23.1: Restoring brings back the members and the todos trashed with the project. Todos trashed earlier stay in trash
- AC-23.2: A permanently deleted project can't be restored
- AC-23.3: A collaborator gets 403 `forbidden`
- AC-23.4: A non-member gets 404 `not_found`
- AC-23.5: The project trash is cursor-paginated

## US-24: Purge old trash

As a project owner, I want trash older than 30 days to be purged, so that deleted data doesn't stay forever.

- AC-24.1: A trashed todo is kept at 29 days and purged after 30
- AC-24.2: A trashed project is purged after 30 days
