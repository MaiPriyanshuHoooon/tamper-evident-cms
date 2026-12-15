# 20 Proving that no outside connection is made

**Analogy:** a guard at the only gate writes down every vehicle that leaves. At the end of the day the log shows whether anything went beyond the compound, whoever was driving.

**Technical:**
- A program reaches the network only by asking the operating system kernel (system calls such as `connect` and `sendto`). The tool `strace` writes down each of those calls with the address asked for.
- The test runs each of our programs under `strace` and reads the log. Any address that is not internal fails the test.
- **Internal** means: this machine, the private ranges `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, and IPv6 unique local addresses (`fc00::/7`). Link-local addresses (`169.254.x.x`) are not internal, because cloud metadata services answer there.
- Because the test watches the kernel, it sees connections made by any library, not only by our own code.

**In our system:**
- NFR-OPS-01. Code: `server/internal/netcheck/`. The test builds every program in `server/cmd/` and traces it.
- A check of the checker: a small test program connects to `8.8.8.8` (a UDP connect, so no packet is sent) and the test expects it to be caught.
- **Limit:** the programs have no features yet, so they only start and stop. As each program gains a run mode, the test must run it with a test configuration.
- **Limit:** `strace` runs on Linux only, where the servers run.
