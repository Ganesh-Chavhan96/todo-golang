// Short names for the generated DTOs. Run "npm run gen:api" after a spec change.
import type { components as Auth } from './gen/auth.ts';
import type { components as Todos } from './gen/todo.ts';

type AuthSchemas = Auth['schemas'];
type TodoSchemas = Todos['schemas'];

export type User = AuthSchemas['User'];
export type RegisterRequest = AuthSchemas['RegisterRequest'];
export type LoginRequest = AuthSchemas['LoginRequest'];
export type RefreshRequest = AuthSchemas['RefreshRequest'];
export type TokenResponse = AuthSchemas['TokenResponse'];

export type ErrorBody = TodoSchemas['Error'];
export type ErrorCode = ErrorBody['error']['code'];
export type FieldIssue = ErrorBody['error']['details'][number];

export type Project = TodoSchemas['Project'];
export type ProjectCreate = TodoSchemas['ProjectCreate'];
export type ProjectPage = TodoSchemas['ProjectPage'];
export type Member = TodoSchemas['Member'];
export type MemberPage = TodoSchemas['MemberPage'];
export type Todo = TodoSchemas['Todo'];
export type TodoStatus = TodoSchemas['TodoStatus'];
export type Priority = TodoSchemas['Priority'];
export type TodoCreate = TodoSchemas['TodoCreate'];
export type TodoUpdate = TodoSchemas['TodoUpdate'];
export type TodoMove = TodoSchemas['TodoMove'];
export type TodoPage = TodoSchemas['TodoPage'];
export type Subtask = TodoSchemas['Subtask'];
export type SubtaskCreate = TodoSchemas['SubtaskCreate'];
export type SubtaskUpdate = TodoSchemas['SubtaskUpdate'];
export type SubtaskPage = TodoSchemas['SubtaskPage'];
export type TrashedTodo = TodoSchemas['TrashedTodo'];
export type TrashedTodoPage = TodoSchemas['TrashedTodoPage'];
export type TrashedProject = TodoSchemas['TrashedProject'];
export type TrashedProjectPage = TodoSchemas['TrashedProjectPage'];
export type Invitation = TodoSchemas['Invitation'];
export type InvitationCreate = TodoSchemas['InvitationCreate'];
export type InvitationPage = TodoSchemas['InvitationPage'];
export type EventType = TodoSchemas['EventType'];
export type ActivityEvent = TodoSchemas['ActivityEvent'];
export type ActivityPage = TodoSchemas['ActivityPage'];
