# Project, invitation and member stories

Index and step glossary: [README](README.md).

Roles are per project. A non-member always gets 404 `not_found`, never 403. A collaborator who tries an owner-only action gets 403 `forbidden`.

## US-07: Create and view projects

As a user, I want to create projects and see my project list, so that I can organise my todos.

- AC-07.1: A new project is private, and its creator is the owner
- AC-07.2: A project without a name gets 400 `validation_failed`
- AC-07.3: The list holds exactly the projects I own or collaborate on
- AC-07.4: The list is cursor-paginated, 25 per page by default, with no duplicates across pages

## US-08: Rename and describe a project

As a project owner, I want to change the name and description, so that they stay accurate.

- AC-08.1: The owner can rename and describe the project
- AC-08.2: A collaborator gets 403 `forbidden`

## US-09: Delete a project

As a project owner, I want to delete a project, so that it leaves my list but can still be recovered.

- AC-09.1: The project and its todos move to trash together and then read as 404
- AC-09.2: A collaborator gets 403 `forbidden`
- AC-09.3: Deleting a project cancels its pending invitations, and restoring it doesn't revive them

## US-10: Keep projects hidden from non-members

As a project member, I want non-members to see nothing, so that the project's existence isn't revealed.

- AC-10.1: Every project, member, invitation, todo, subtask, trash and activity request from a non-member gets 404 `not_found`
- AC-10.2: A project that doesn't exist looks the same as a hidden one
- AC-10.3: A project is private until a collaborator accepts, and then it's shared
- AC-10.4: A project is private again when the last collaborator is gone

## US-11: Invite a collaborator

As a project owner, I want to invite a registered user by email or username, so that we can work together.

- AC-11.1: Inviting by email or username puts the invitation in the invitee's inbox
- AC-11.2: An unregistered identifier gets 400 `validation_failed`
- AC-11.3: A second pending invitation for the same user and project gets 409 `conflict`
- AC-11.4: Inviting an existing member gets 409 `conflict`
- AC-11.5: A collaborator gets 403 `forbidden`
- AC-11.6: After an invitation expires, the owner can invite the same user again

## US-12: Respond to invitations

As an invited user, I want to see, accept and decline invitations, so that I choose which projects I join.

- AC-12.1: The inbox lists my invitations of every status, newest first
- AC-12.2: Accepting makes me a collaborator
- AC-12.3: Declining leaves me a non-member
- AC-12.4: Anyone but the invitee gets 404 `not_found`
- AC-12.5: A pending invitee is still a non-member
- AC-12.6: The inbox is cursor-paginated

## US-13: Cancel and expire invitations

As a project owner, I want pending invitations to be cancellable and to expire, so that old ones can't be used.

- AC-13.1: The owner can list the project's invitations of every status, newest first
- AC-13.2: Accepting a cancelled invitation gets 409 `conflict`
- AC-13.3: Accepting an invitation after 7 days gets 409 `conflict`
- AC-13.4: A collaborator gets 403 `forbidden` when cancelling
- AC-13.5: The list of a project's invitations is cursor-paginated
- AC-13.6: A collaborator gets 403 `forbidden` when listing the project's invitations

## US-14: List and remove members

As a project owner, I want to see and remove members, so that I control who has access.

- AC-14.1: The owner can list the members
- AC-14.2: A removed collaborator gets 404 from the next request on
- AC-14.3: A collaborator gets 403 `forbidden` when removing a member
- AC-14.4: The member list is cursor-paginated
- AC-14.5: Removing a collaborator unassigns their todos in the project and increases each todo's version
- AC-14.6: A collaborator can list the members
- AC-14.7: Removing the owner gets 409 `conflict`

## US-15: Leave a project

As a collaborator, I want to leave a project, so that it no longer appears in my list.

- AC-15.1: A collaborator can leave, and then gets 404 for the project
- AC-15.2: An owner who tries to leave gets 409 `conflict`, because ownership transfer is out of scope
- AC-15.3: Leaving unassigns my todos in the project and increases each todo's version
