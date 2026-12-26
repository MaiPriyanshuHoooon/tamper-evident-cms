# The English sentence is the key

**Everyday picture.** A phrase book is opened at the sentence you already know. You look up "Where is the station?" and read the other language beside it. If the book has no entry, you still have your own sentence.

**The technical picture.** A page asks for `t("Sign out")`. The function looks up that English sentence in the Hindi list. If it is there and Hindi is chosen, the Hindi is shown. If not, the English is shown, never an empty place or a code name.

**Whole sentences, with blanks.** Languages order words differently. So the program keeps "Showing {n} of {total}." as one sentence, and Hindi puts `{total}` first. A sentence is never built by joining pieces.

**Words to read and values to send.** A choice shows "हाँ" but sends the same value as before. What is signed or recorded never passes through `t()`.

**Where.** `web/src/i18n.tsx`, `web/src/hi.ts`, ADR-055.
