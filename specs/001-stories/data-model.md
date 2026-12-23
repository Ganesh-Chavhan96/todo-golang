# Data model

This feature stores no data. The stories use the entities in [design §3](../../docs/design/phase2-design.md#3-data-model), and S1-4 writes the DBML. The document model is:

| Item | Fields | Rules |
|---|---|---|
| Story | `US-nn`, title, role, goal, benefit | Has one feature file |
| Acceptance criterion | `AC-nn.m`, text | Belongs to one story. Has at least one scenario |
| Scenario | name, `@AC-nn.m` tag, steps | Carries exactly one AC tag |
| Step | keyword, phrase | Matches the glossary |
