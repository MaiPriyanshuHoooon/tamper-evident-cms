# Workflow state worked out from the ledger

A case moves through 12 steps (FR-WF-01). The system must refuse any action taken out of order, and every action must leave exactly one ledger block (FR-WF-09).

## The state is never stored on its own
The case and item tables have a "status" column, for lists and screens. It decides nothing. The state of a case is worked out each time from the case's own ledger blocks, read in order:
1. Start with no case.
2. The registration block gives the case the state *submitted* and lists its items.
3. Each later block is one action. The rules table says, for that action, which case states allow it, which item states it needs and what the new states are.
4. The result is the state after the last block.

So the ledger stays the master copy (FR-LED-04). A changed status column cannot move a case forward.

## Case state and item state
Steps 5–7 and 11–12 happen per item: each item has its own state (assigned, received, verified, reported, re-sealed, returned, and so on). The case moves on only when every item has reached the needed state, for example to technical review only when every item is reported or marked "Not examined". After release, an item marked "Not examined" is still re-sealed and returned, or kept.

## Saving an action
1. The action is checked for the right kind: custody and decision actions need the officer's DSC signature; the report download and comments are session actions (ADR-014).
2. Under the ledger lock, in one transaction, the case's blocks are read, the state is worked out, and the rules table is asked whether the action is allowed now.
3. If it is, the block is added in the same transaction. If not, nothing is saved.

Because the check runs under the lock, two officers acting at the same moment cannot both pass the check: the second one sees the first one's block.

## What a refusal looks like
- *Out of order:* the action is not allowed in the case's or the item's present state.
- *Unknown item:* the action names an item mark the case does not have.
- *Wrong kind:* a custody action without a DSC signature, or a session action carrying one.
