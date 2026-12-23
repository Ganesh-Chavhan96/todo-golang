# Quickstart: check the auth contracts

Run from the repository root. Needs Node and buf 1.76.

```bash
npx --yes @redocly/cli@2.98 lint api/openapi/auth.yaml
buf lint
buf build
```

All three finish with no errors. To try code generation without adding files to the repo (needs Go):

```bash
buf generate -o <empty-temp-directory>
```
