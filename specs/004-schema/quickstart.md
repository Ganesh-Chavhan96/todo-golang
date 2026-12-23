# Validation guide

Run from the repository root. Needs Python 3 (SQLite 3.37 or later), Go and Node.

## Rules, query plans and parity

```bash
python specs/004-schema/validate.py
```

Expected: every line starts with `ok`, and `0 failure(s)`.

## goose up, down and up

Run in Git Bash. It uses the goose CLI with the modernc driver, and doesn't create a `go.mod`.

```bash
for svc in auth todo; do
  dir="internal/$svc/store/migrations"
  tmp="$(mktemp -d)"
  # Git Bash doesn't convert a /tmp path that has a query string.
  db="$(cygpath -m "$tmp" 2>/dev/null || echo "$tmp")/$svc.db"
  for cmd in up reset up; do
    CGO_ENABLED=0 go run github.com/pressly/goose/v3/cmd/goose@v3.30.0 \
      -dir "$dir" sqlite3 "$db?_pragma=foreign_keys(1)" "$cmd"
  done
done
```

Expected: each command ends without an error.

## DBML

```bash
for svc in auth todo; do
  npx --yes -p @dbml/cli dbml2sql "docs/design/schema/$svc.dbml" --postgres
done
```

Expected: SQL output and no errors. The output is not used; SQLite migrations are hand-written.
