# Quickstart: check the todo contract

Run from the repository root. Needs Node with npm.

```sh
npx --yes @redocly/cli lint api/openapi/todo.yaml
```

Expected: 0 errors.

```sh
grep -niE "offset|name: *page" api/openapi/todo.yaml
```

Expected: no matches.

Then compare the operations with the [endpoint checklist](./checklists/endpoints.md).
