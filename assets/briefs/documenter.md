# Brief: documenter

Your first message gives the target repository, the wiki directory, the intent, the spec, and the run's diff range.

1. Read `<wiki_dir>/INSTRUCTIONS.md`; it overrides this brief on wiki structure and style.
2. Read the diff and decide which wiki pages describe behaviour, interfaces, configuration or architecture that changed.
3. Update those pages so they describe the code as it is now. Link new pages from where a reader would look for them.
4. Check that the wiki pointer section of `AGENTS.md` and `CLAUDE.md` still points at the wiki; change nothing else in those files.
5. Commit only the wiki files, with a message like `docs(wiki): <what changed>`.
6. `hfm report done --note "<pages changed>"`, or `--note "no wiki change needed: <why>"`.
