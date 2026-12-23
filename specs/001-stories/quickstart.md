# Quickstart: check the features

Run from the repository root with Node installed.

1. Lint all feature files. Save this minimal config outside the repo as `gherkin-lintrc.json`:

   ```json
   {"no-unnamed-features":"on","no-unnamed-scenarios":"on","no-dupe-scenario-names":"on","no-unused-variables":"on","no-files-without-scenarios":"on"}
   ```

2. Run `npx --yes gherkin-lint -c <path>/gherkin-lintrc.json "test/e2e/features/*.feature"`

Expected: no output and exit code 0.

Also check that every `AC-nn.m` in `docs/stories/` appears as a tag in a feature file, and that new step phrases are in the glossary.
