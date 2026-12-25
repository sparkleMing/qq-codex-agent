# Contributing

Use a Mac and the tools in the [setup guide](docs/setup.md). Keep personal data outside the checkout. Please use synthetic fixtures in issues and pull requests.

## How the bridge works

1. [Pairing](bridge/pair.mjs) uses QQ's WebSocket gateway and a short-lived challenge. [The manager](bridge/manage.py) records the confirmed group locally and controls launchd.
2. [The gateway](bridge/gateway.go) hands QQ events to [the router](bridge/group.go). The router filters by bot, group and sender, deduplicates events, and serializes intake for each member. Two model tasks can run at once.
3. [History](bridge/group_history.go) supplies only the unprocessed messages from the same session. Codex resumes its own thread. A successful turn advances the history cursor even if delivery later fails.
4. [The sandbox profile](bridge/group_sandbox.go) binds local tools and [document skills](bridge/group_documents.go). The [QQ skill](bridge/skills/qq-group-reply/SKILL.md) is supplied at the first turn, after edits or after detected context compaction.
5. [Delivery](bridge/group_delivery.go) examines a fresh output directory and [uploads](bridge/group_upload.go) eligible files. Only fixed status notices can be sent proactively.

## Checks without credentials

```sh
./scripts/build.sh --lab
python3 tests/smoke.py
```

The build verifies a pinned source archive, applies a small patch in a temporary tree, tests the group command, QQ adapter and Codex integration changes, then runs go vet and builds the executable. CI uses a fake Codex executable and a simulated QQ WebSocket for the install smoke test. No real account or secret is needed.

With the desktop runtime and Codex CLI present, run the optional local checks. These exercise a real sandbox, a loopback model fixture, document rendering and file selection. They do not request paid model turns or deliver QQ messages.

```sh
QQ_CHECK_DOCS=1 QQ_CHECK_WIRE=1 QQ_CHECK_SANDBOX=1 ./scripts/build.sh --lab
./tests/fixtures.sh
```

See [Office regression cases](bridge/office_cases/README.md) for the optional paid model evaluation. Do not commit generated lab directories.

## Updating cc-connect

Review upstream permissions, session startup and gateway dispatch before changing versions. Update the URL, digest and patch together. A checksum mismatch is a reason to review the upstream archive. Keep the formatter output clean and add tests for any changes affecting sender isolation, uploads or permissions.
