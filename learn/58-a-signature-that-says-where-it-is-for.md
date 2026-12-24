# A signature that says where it is for

## The problem
- To sign in, your token signs a line of random text. The server checks the signature.
- A dishonest server can ask another server for such a line and show it to you. Your signature would then sign you in there, not here.

## The idea
- The line itself says what it is for and which server it is for.
- Your signing program compares that address with the page that asks. If they differ, it signs nothing.
- The window shows both, so you can check them too.

## What it does not do
- It does not protect a computer that is itself taken over. The signing program must be the real one.
