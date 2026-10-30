# Applying without overwriting your edits

The complete source tree is included. To update your existing checkout:

    python3 handoff/apply.py --repo /absolute/path/to/korix

This is a dry-run. It compares every changed file to the frozen delivered
baseline and the new version. If your file differs from both, it stops without
writing anything and lists the conflicts. Merge those paths manually, keeping
your edits, then run the dry-run again. Existing new-version bytes are skipped.
Only after a clean preview:

    python3 handoff/apply.py --repo /absolute/path/to/korix --apply

Do not edit the checkout during apply. A private sibling backup stores replaced
files. No git reset/checkout/delete is used. Unrelated files and local branches
are not changed. A crash can leave a partial update; rerunning the dry-run accepts
already-applied new bytes and reports what remains. No Docker/model call occurs.

Frozen baseline: 27fef12683c6aef3cb9977db595f8d64c3adde8d.
The changes manifest excludes this helper directory itself; use the helper from
the downloaded full tree. The full tree is for a fresh directory, not a reason
to overwrite your edited checkout by copying it wholesale.
