# Security

AccountFence keeps the Claude Code accounts of one person apart. It protects from mistakes, not from a
program that is deliberately trying to get around it, and on Windows the protection of files is weaker:
the limits are listed in the [README](README.md#good-to-know).

## Reporting a problem

If one account can read or change another's files outside those limits, or if the app exposes the computer in
any other way, please report it privately: press **Report a vulnerability** in the
[Security tab](https://github.com/endjneer/accountfence/security), or write to contact@accountfence.dev.
Please do not open a public issue. The version, the operating system and the steps to repeat it are enough.

Only the latest release gets fixes. A new one is announced on the
[releases page](https://github.com/endjneer/accountfence/releases): press **Watch > Custom > Releases** on
GitHub to be told.

## Checking a download

The packages are built by GitHub from the source in this repository, but they are not signed by Apple or
Microsoft. From the first release after 0.8.1 you can check where a file comes from with the
[GitHub CLI](https://cli.github.com):

```
gh attestation verify FILE --repo endjneer/accountfence
```

`SHA256SUMS.txt`, next to the packages, only tells that a file arrived whole:

```
sha256sum --ignore-missing -c SHA256SUMS.txt           # Linux
shasum -a 256 --ignore-missing -c SHA256SUMS.txt       # macOS
Get-FileHash AccountFence-VERSION-Setup.exe            # Windows (PowerShell), to compare by eye
```

The Linux and Windows packages can also be built again: on Ubuntu 24.04, `app/build.sh VERSION` on the same commit
and with the same version of Go gives the same files byte for byte.
