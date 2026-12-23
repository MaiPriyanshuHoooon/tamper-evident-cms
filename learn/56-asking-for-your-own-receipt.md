# Asking for your own receipt

## The problem
- An officer signs a record. The web page sends it to the main server, which saves it and sends it to the Auditor server.
- Whoever controls the main server could keep the record back, or save something else. The page would still say "saved".

## The idea
- The officer's own program writes down what was signed.
- It then asks the Auditor directly: "Do you have it?" The answer is the Auditor's signed receipt.
- The program checks three things: the receipt is signed with the Auditor's key, it belongs to the block sent with it, and the block holds exactly the bytes the officer signed.
- No good receipt after 5 minutes: the officer is warned and tells the Auditor.

## Why the program and not the page
- The page comes from the main server, so it cannot be the one to check the main server.
- The program has the Auditor's address and key from installation. The page cannot change them.

## What it does not do
- It cannot force the record to be saved. It makes a missing record visible to the person who signed it.
- It asks only while the officer's token is unlocked.
