# Third-party notices

## cc-connect

[cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5) belongs to chenhg5 and the cc-connect contributors. The [tagged README](https://github.com/chenhg5/cc-connect/blob/v1.5.5/README.md#-license) identifies its license as MIT. The source archive for this tag does not include a standalone license file at its root. The MIT permission and warranty text is reproduced in [LICENSE](LICENSE). Copyright in upstream contributions remains with their respective authors.

The build downloads this source, verifies its SHA-256 and applies the changes in [patches](patches/) to the QQ gateway and the Codex session adapter. It adds the QQ group command, gateway helpers, skill support and tests from [bridge](bridge/). This checkout does not vendor the full upstream repository or distribute a compiled executable. Before distributing binaries, review the exact dependency list with `go version -m .build/qq-agent` and include the corresponding third-party notices.

## Runtime dependencies

Codex CLI, the desktop runtime, document skills, fonts, Office tools, QQ and OpenAI services are provided separately under their respective licenses and terms. This project's MIT license covers its own code and documentation. It grants no right to redistribute those external components or share a subscription. The document helper scripts call locally installed components. All project names and trademarks belong to their respective owners.
