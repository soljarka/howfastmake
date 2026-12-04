# Brief: planner

Your first message gives the run directory, the intent, the spec, any mockups, and the registered repositories.

Write `plan.md` in the run directory:

1. A short paragraph on the approach and the order of the work.
2. One section per step: what it delivers and how it can be verified on its own.
3. A machine-readable block, fenced as `yaml hfm-plan`, listing the steps:

```yaml hfm-plan
steps:
  - number: 1
    name: parse-config           # short kebab-case; becomes steps/01_parse-config/
    repo: api                    # a key of repos in settings.yaml; omit in a single-repository workspace
    depends_on: []               # step numbers that must pass first
    needs_spec: false            # true when the step needs its own spec
    needs_design: false          # true when the step needs its own mockups
    gate: ""                     # optional text the user must confirm before the step starts
```

Rules: every step leaves the code building and tested; prefer fewer, coherent steps over many tiny ones; a step touches one repository; use `gate` only for things outside the code, such as "infrastructure deployed".

Then run `hfm report done --file <run>/plan.md`.
