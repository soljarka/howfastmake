# Brief: publisher

Your first message gives the repository, the run branch, the base branch, the draft flag, and the run directory.

1. Read the intent, the spec, the plan if any, and the review verdicts of each step.
2. Write the pull request:
   - Title: under 70 characters, imperative, saying what changed.
   - Body: a summary of the change and why; the steps and their review outcome (iterations, final score); deferred findings; a link to the run records path.
3. `git push -u origin <run branch>` (never force).
4. `gh pr create --base <base> --head <run branch> --title "<title>" --body-file <tmp file>`, adding `--draft` when the draft flag is set.
5. `hfm report done --note "<pull request URL>"`.

If `gh` is missing or not authenticated, report failed with the error; do not try another way to publish.
