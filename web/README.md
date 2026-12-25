# Web frontend

A small React, Vite and TypeScript app: login and register, project list, Kanban board with drag and drop, and todo detail with subtasks.

It is served from the same origin as the API, so there is no CORS.

## Run with Compose

From the repository root:

```sh
task secrets   # once
task up
```

Open <http://127.0.0.1:8080/>. Traefik routes `/` to the `web` container (nginx on port 5173) and the API paths to the services.

## Run in development

Node 24.15 or later is needed. CI and the image use Node 26.

```sh
task up        # in the repository root, for the API
cd web
npm ci
npm run dev
```

Open <http://localhost:5173/>. The Vite server proxies `/api` to `http://127.0.0.1:8080`.

## Scripts

| Command           | What it does                                          |
| ----------------- | ----------------------------------------------------- |
| `npm run dev`     | Starts the Vite server                                |
| `npm run build`   | Type-checks and builds into `dist/`                   |
| `npm run lint`    | Runs ESLint                                           |
| `npm test`        | Runs Vitest in watch mode; add `-- --run` for one run |
| `npm run format`  | Formats the files with Prettier                       |
| `npm run gen:api` | Generates `src/api/gen` from `../api/openapi`         |

Run `npm run gen:api` after a change to the OpenAPI specs, and commit the result. Don't edit the generated files.

## Layout

| Path             | Contents                                                                                   |
| ---------------- | ------------------------------------------------------------------------------------------ |
| `src/api`        | HTTP client, session and token refresh, error mapping, calls per resource, generated types |
| `src/features`   | `auth`, `projects`, `board` and `todo` screens                                             |
| `src/components` | Shared components and hooks                                                                |
| `src/test`       | Test setup and the `fetch` mock                                                            |

## Tokens

- The access token is kept in memory only. The refresh token is in `sessionStorage`, so a reload keeps the session and closing the tab ends it.
- Refresh tokens are single use, and reusing one revokes its whole family. The client therefore runs one refresh at a time and retries a request once. If the server rejects the refresh token (400 or 401), you are sent to the login page. After a network or server error the token is kept, an error says that signing in is temporarily unavailable, and the next request tries again. If the server had already rotated the token but the response was lost, that next try counts as reuse and you must log in again.
- Limitation: a duplicated browser tab copies `sessionStorage`. The first tab to refresh wins, and the other one logs both out.

## Not included

The invitation inbox, member management, trash and activity feed screens aren't built yet.
