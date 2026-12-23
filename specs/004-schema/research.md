# Research

| Decision | Rationale | Alternatives |
|---|---|---|
| `STRICT` tables | Rejects wrong types, at no cost | Type affinity only |
| `priority` is an integer (1 low, 2 medium, 3 high) | Sorts in the right order | Text, which sorts as high, low, medium |
| `due_date` is nullable text | The design doesn't say date or date-time. Text holds either; S1-3 fixes the format | A `CHECK` on one format |
| Partial indexes for live, trashed, pending and unsent rows | Small indexes that match the queries | Full indexes with the flag as a column |
| Extra full index `todos(project_id)` | Partial indexes can't serve the cascade from `projects` | Make one list index non-partial |
| No foreign key from `outbox` or `activity` to `projects` | Events must survive a purge, and can arrive after it | `ON DELETE CASCADE`, which loses unsent events and makes late events fail |
| `refresh_tokens.replaced_by` references the table, `ON DELETE SET NULL` | Cleanup of one token never breaks another | No reference |
| One `00001_init.sql` per database | Nothing is deployed yet | One file per table |

## Notes for the store work items

- **Time format:** keyset order and purge cut-offs compare text, so S2-1 must write one fixed width, such as `2006-01-02T15:04:05.000Z`. Go's `RFC3339Nano` trims trailing zeros and sorts wrongly.
- **Due date sort:** a row comparison with `NULL` is never true, so page in 2 parts. Dated: `(due_date IS NULL) = 0 AND (due_date, id) > (?, ?) ORDER BY due_date, id`. Undated: `(due_date IS NULL) = 1 AND due_date IS NULL AND id > ? ORDER BY id`. Ordering each part by the full `(due_date IS NULL, due_date, id)` adds a temporary sort.
- **Purge of a project:** delete its `activity` rows explicitly. An event consumed after the purge leaves an orphan row that no request can reach.
- **Connection:** `foreign_keys=ON` is required for references and cascades (S2-1).
