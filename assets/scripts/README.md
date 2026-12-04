# hfm scripts

Deterministic Python 3 scripts the engine runs, standard library only. Each reads its arguments and files, writes JSON to stdout, and exits non-zero on failure. You may edit them; the engine reads them at the moment of use.

Planned set (shipped from the milestone noted):

- `scaffold.py`: create the record directories of a run (M4).
- `validate_lane.py`: schema check of one review lane file (M4).
- `review_summary.py`: combine lane files into `summary.json`, with no judgement (M4).
- `metadata.py`: render `.metadata.md` from the run state (M5).
