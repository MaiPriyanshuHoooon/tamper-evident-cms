# 79. A step that waits for a second person

## The problem
- An analyst finds a seal broken. The seal number is right.
- Refusing the item would lose the record of what was found.
- Going on alone would leave the decision to one person.

## Everyday analogy
- A bank clerk notes a torn cheque and puts it aside. A manager signs before it is paid.

## The idea
- Record what was found at once, with a note and a photograph.
- Put the item in a state where no work is possible.
- A second person signs a decision with a reason: go on, or send back.
- The order is in the ledger, so the Auditor can see that no work came before the decision.

## In this system
- `items.received` records the broken seal. `item.seal_accepted` or `item.not_examined` ends the wait (FR-WF-05).
