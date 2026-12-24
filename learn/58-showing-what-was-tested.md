# Showing what was tested, and what was not

**Everyday picture:** a vehicle inspection sheet. Each item is ticked, crossed or marked "not looked at". A blank line must never read as a tick.

- Validation asks: is this system fit for the work, and how do we know?
- Each requirement has an ID. A test names the ID it proves, so the list of tests for a requirement can be made by a program.
- A test that was skipped or never started looks like silence. So the list of expected tests comes from the source, and the results are laid over it. What has no result is "not run".
- Results mean something only for one version. The commit is written down with them, and results of another commit are refused.
- A passing test can cover only part of a requirement, for example a smaller file than the requirement asks for. A person writes that down, and the requirement is then not shown as passed.
- Some things no test on one computer can show: a real DSC token, real storage, a real network. They are listed as not checked.
- People decide. The record is signed on paper.
- Where: `tools/validation_record.py`, `tools/validation_by_hand.json`.
