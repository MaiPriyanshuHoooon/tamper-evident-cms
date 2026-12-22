# 34. Asking with a number used once

## The problem
The main server asks the Auditor: "how many records of case 311/2026 do you hold?" The answer is signed, so nobody can make one up.

But an old signed answer is still a signed answer. Someone who kept yesterday's answer could give it again today, after removing the records added since.

## The idea
- The question carries a new random value, called a **nonce** ("number used once").
- The Auditor puts the value into what it signs.
- The asker accepts an answer only if it carries the value of this question.

An old answer carries an old value, so it is refused.

## In this system
The main server makes 16 random bytes for each question. See `walkthrough/P1-mvp/M6-auditor/F6.8-checks-before-release.md`.
