# Breakdown effort

20 points means this task would take you the entire day to finish even if you maintained your own good-day pace the whole day. Estimate elapsed work at that pace, including setup and cleanup. A brief exhausting task can still take little time at that pace. The scale has no universal hour conversion. Today's scheduling budget is a separate input.

A local heuristic can prefill a rough estimate from each step's own action and conditions. Show the signals it used. Ask for conditions or offer an editable estimate when detail is sparse. When a step appears to take more than a day at the person’s good-day pace, offer further breakdown before proposing a score.

The original parent estimate is a separate reference. For example, “clean house” might initially be 5, while seven rooms can independently score 2, 3, 4, 5, 6, 7, and 8. The parent then shows 35, derived from current visible actionable descendants. Editing a leaf updates that derived value. Intermediate groups contribute no additional effort, and the scheduler skips the group itself.

The v2 save contract sends ordered `steps` with a `title` and a whole-number `effort` from 1 through 20 for each entry. The Go model receives those values in order through `TaskBreakdownPlan.Steps` and `TaskBreakdownPlan.Efforts`. The v2 read contract returns the derived group effort.
