Use several Claude Code accounts on one computer, each with its own login, history and folders.

| System | Download |
|---|---|
| Ubuntu, Debian, WSL | `accountfence_{{V}}_amd64.deb` (`arm64` for ARM) |
| macOS (Apple silicon and Intel) | `AccountFence-{{V}}.dmg` |
| Windows | `AccountFence-{{V}}-Setup.exe` |
| Other Linux | `accountfence-{{V}}-linux-amd64.tar.gz` (`arm64` for ARM) |

See the [installation steps](https://github.com/endjneer/accountfence#install). You need [Claude Code](https://code.claude.com/docs/en/setup) already installed.

**Good to know**
- The packages are not signed by Apple or Microsoft. Windows SmartScreen shows a warning. On macOS, allow the app the first time in System Settings > Privacy & Security > **Open Anyway**.
- On Windows, files are kept apart by rules and checks, not by a sandbox. For real separation, use WSL.
- To update, install the new package over the old one. Then close and reopen the Claude sessions that were open. Only the latest version gets security fixes.
- To check a download: `sha256sum --ignore-missing -c SHA256SUMS.txt` tells that it arrived whole, `gh attestation verify FILE --repo endjneer/accountfence` that GitHub built it from this source.

Independent project, not affiliated with Anthropic.
