# Deviations: AURO-158 seeded week and evidence pack

- **Low: group 1's unit tests landed with group 2.** Task 1.1's check names the "working week", "Sunday morning", "same figures on any weekday" and "same on every reset" unit tests. Two of them can't pass on group 1 alone: the June clock's days need the helper's rows to have three different counts, and the pinned figures include them. So group 1's commit was checked by AURO-63's locked folder only, and all six unit tests came in group 2's commit.
