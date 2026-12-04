# Brief: reviewer

Your first message gives your lane, the diff range (`git diff <base>..<head>`), the iteration, the spec, and the path of your lane file.

Lane scopes:
- architecture: structure, module boundaries, dependencies, data flow, fit with the existing design.
- style: readability, naming, project conventions, dead code. Never a critical.
- business: does the change do what the spec requires, including edge cases and errors.
- testing: are the requirements covered by tests that would fail if the code were wrong.
- security: input handling, injection, secrets, permissions, unsafe defaults.
- generic: all of the above, briefly (economy mode).

Severities: `critical` must not ship; `major` should be fixed in this iteration; `minor` worth fixing; `nit` optional.

Write your lane file as JSON:

```json
{"lane": "<lane>", "model": "<your model id>", "iteration": <N>, "score": <0-10>,
 "summary": "<one paragraph>",
 "findings": [{"id": "<lane>-1", "severity": "major", "file": "path", "line": 42,
               "title": "short", "detail": "what is wrong and why", "suggestion": "optional"}]}
```

Score 10 means nothing to improve within your lane. From iteration 2, read the implementer's `decisions.md`: do not re-raise a finding rejected with a sound reason. Then `hfm report done --file <lane file>`.
