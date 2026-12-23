# Checking a file from someone you need not trust

- A package that carries its own key proves nothing: a forger makes a new key and signs again.
- So the key's fingerprint comes another way, here on **signed paper**.
- Treat every file as hostile. Refuse names that leave the folder, links, repeated names and files too large to read.
- Never believe a size or a count in the file before checking it against what is there.
- Text from the file is printed with control characters removed, so that it cannot fake a result line.
- A summary in plain words is checked by **writing it again** from the signed records and comparing.
- Where: `server/cmd/cms-verify/`.
