Build a harness on top of claude code and herdr core which will orchestrate claude code sessions to create software.
We'll call this harness "howfastmake" (hfm).


Key ideas:
- The harness will run background sessions that represent different roles, such as coder, reviewer, planner, observer, etc.
- Every role will have it's dedicated agent spec, describing their scope, available tools, etc.
- Session lifecycle will be managed through herdr core.
- When needed, sessions may communicate with each other through herdr core messaging.
- Work always starts with intent.md. It's a human-written document, describing what needs to be build.
Usually a business feature, also may contain some technical considerations.
- The flow is flexible. The harness will decide which steps are needed and when, relying on a decision llm, like jev.
- An average flow can be as follows:
  - Spec: Grill the user and write a spec.
  - Design: discuss UI design and create mockups
  - Plan: Write a high level plan based on intent.md. This plan is needed when implemention should be split into steps, for example, when it involves multiple repositories that depend on each other, when parts of the feature depend on infrastructure that needs to be deployed, etc, or the scope of work is too large.
  - Step spec: Grill the user and write a step spec.
  - Design: discuss UI design and create mockups
  - Implement: implement the spec. If pair-programmer is present, implementer will only conclude it's work once the pair-programmer approves.
  - Pair-program: another session watches the spec and live changes in parallel, and critiques the implementer.
  - Review panel: a panel of concurrent subagents, each reviewing their own scope (architecture, coding style, business, testing, security, and/or a single generic reviewer when we want to save tokens) + a dedicated non-claude model. Reviews get aggregated, and if the average score is below threshold or there are critical findings, work gets returned to the implementation phase for another run. 
  - Publish: create pull request 

- If the task is trivial enough, the plan or additional specs might not be needed, in that case, those steps
can be skipped.

- Each hfm run creates hierarchical records for tracking state and documentation. The structure can be something like this:

- docs (dir)
  - yyyy-mm-dd_feature-name (dir)
    - intent.md
    - spec.md
    - plan.md
    - mockups (dir)
      - ... //static mockup files
    - steps (dir)
      - [number]_[plan-step-name] (dir)
        - spec.md
        - .iterations (dir)
          - [number] (dir)
            - review (dir)
              - lanes (dir)
                - architecture.json
                - style.json
                - codex.json
                - ...
              - summary.json
            - decisions.md //Coder documents how it handled findings from a previous iteration.
    - .metadata.md //pull request, commit ids, etc

- Each document type belongs to a specific session/role. Implementer can't edit spec.
If during implementation spec adjustment becomes necessary, it must be communicated to the spec worker. 

- User can chat with the harness and tell it to adjust the flow on the fly. For instance,
tell that another review run is not needed, or additional mockup step is necessary, etc.

- Run documentation is historical and should not be treated as an up-to-date spec. Older records can become obsolete, because later runs override older specs.

- For every role, harness creates a dedicated herdr core session with its dedicated agent spec, and destroys it when no longer needed, or keeps for future use (for instance, when we need to retain context between iterations).

- The process is visualized with claude code mods, as a diagram. Each box represents a role, with colour coding (idle, waiting for input, working). 

- When possible, use deterministic scripts instead of reasoning to save tokens. For example, review summary
can be implemented as a script that combines jsons created by the review panel. Use python.

- When hfm is initialized in a workspace, do the following: 
  - create .hfm directory with settings.yaml with all configuration parameters (for instance, max number of review iterations, interactivity of each role, etc). Also all prompt briefs that users can adjust to their liking.
  - create local .claude directory with agent specs for every role, also for users to adjust if necessary.

- All roles should be aware of intent.md, main spec.md, step spec.md that's relevant for it's part of the plan.
