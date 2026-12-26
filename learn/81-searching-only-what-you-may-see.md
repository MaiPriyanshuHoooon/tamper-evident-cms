# Searching only what you may see (FR-AUTH-03)

## The problem
A search box can leak. "1 case found that you may not see" tells that the case exists. So does a count over all cases.

## The rule
- Put the rule of who may see a case **into the query**, not after it.
- Count with the same condition as the page. A number then never includes another's case.
- A search that finds only another's case answers exactly like a search that finds nothing.

## Words anywhere in the text
An officer remembers "Cyber", not that the station is written "PS Cyber Crime". So each word is looked for anywhere in a field, and all words must be found.

A normal database index is sorted, like a telephone book. It cannot find letters in the middle, so every case the officer may see is read. That is fine for tens of thousands of cases. Beyond that, a trigram index (which lists every group of three letters) is the next step.

## Plain characters
In a database pattern, `%` means "anything" and `_` means "any one character". Here no pattern is used: the database is asked where a text stands inside another, so every character is only itself. The words go to the database apart from the query text, so they can never become part of the query.

## In this project
`server/internal/api/search.go`, `server/internal/api/access.go`.
