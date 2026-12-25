<p align="center">
  🌐 &nbsp; <a href="./README.md">简体中文</a> &nbsp; | &nbsp; <strong>English</strong>
</p>

# QQ Codex Agent

> “Why does this spreadsheet take two pages to print? The second page is just the Notes column.”

If you’re already typing “Send it over,” you’re probably the family Excel person.

**QQ Codex Agent** connects [OpenAI Codex CLI](https://github.com/openai/codex) on your Mac to a QQ group bot. Your family can drop a file into the group chat, mention the bot and open the edited file on their phones.

[Setup guide](docs/setup.md) · [Security and privacy](SECURITY.md) · [Contributing](CONTRIBUTING.md)

## At the print shop

> **Dad**　📎 `Delivery note.xlsx`
>
> **Dad**　`@Helper` Can you fit this on one sheet of A4? Keep the text big enough to read. I need a PDF to send to the shop.
>
> **Helper**　`@Dad` It fits in landscape. The longest note wraps onto a second line. I’ve included the spreadsheet so you can reuse it for the next delivery.<br>
> 📎 `Delivery note.pdf`　📎 `Delivery note - print.xlsx`
>
> **Dad**　`@Helper` Hang on, can you leave a couple of lines at the bottom for a signature?

Dad can pick up where he left off without uploading the file again. Even if someone else sends a spreadsheet in the meantime, his follow-up still goes to his own Codex session.

He can check the PDF on his phone before printing. The bot uses LibreOffice for previews, so page breaks can differ from Microsoft Office. Double-check the figures and pagination.

## Other things to try

- **A shift schedule** — “`@Helper` Swap the Saturday morning and evening shifts. Keep each person’s color and leave the row heights and column widths alone.”
- **Two versions of a contract template in Word** — “`@Helper` Apart from the dates, what changed? Put the old and new wording side by side with the clause numbers.”
- **A photo of a handwritten order** — “`@Helper` Put this in Excel. If you can’t read a number, leave the cell blank and highlight it in yellow. I’ll fill it in.”

You can also ask questions, look things up on the web, make slides or generate images. Document and image tools depend on the host’s installed runtime and account.

## Who sees what?

Each member has a separate Codex thread, history and workspace. Send `@Helper /new` to start fresh without interrupting anyone else. Old files stay on the Mac until you [remove them](docs/setup.md#data-management).

> [!IMPORTANT]
> **Everyone in the group sees the replies and files.** By default, all members, including newcomers, can use the host’s Codex quota. The Mac stores ordinary messages and attachments even when nobody mentions the bot. Only a mention starts a model turn. Relevant content may be sent to OpenAI. Sandboxed tools can reach public sites and could disclose data. Use a trusted group, get consent first and check your account and platform terms.

## Host a QQ bot on your Mac

Keep the Mac awake and signed in. The bot connects to QQ over an outbound WebSocket, so you don’t need a public IP. If someone sends a file while the Mac is asleep, they may need to resend it after the bot reconnects.

1. Follow the [setup guide](docs/setup.md) to install Xcode Command Line Tools, Go, Python 3.11+, Node.js 22.4+ and Codex CLI. Full Office support also needs the local Codex desktop runtime and document skills.
2. Create a bot on the [QQ Open Platform](https://q.qq.com/), select WebSocket and invite it to the group. The group owner needs to enable all-message delivery for files sent before a mention. Allow proactive messages for online and offline notices.
3. Run these commands in Terminal. Sign in, pick the bot from the group’s mention list and send the pairing code in that message. Confirm on the Mac.

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
./qq-agent pair
```

<details>
<summary>Want to try it alone or skip ordinary messages?</summary>

Before pairing, run the command below to limit access to the pairing member, ignore unmentioned messages and attachments, and turn off public shell networking and status notices. For an existing installation, run `./qq-agent stop` first and `./qq-agent start` afterwards.

```sh
./qq-agent configure --group off --history off --public off --presence off
```

You can turn each flag back `on` individually. Changing this setting leaves existing data in place. The bot can only use attachments delivered by QQ. It can’t browse the group’s file archive.

</details>

## Development and tests

The QQ gateway and Codex App Server adapter come from [cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5). The [build patch](patches/cc-connect-v1.5.5.patch) applies only to a temporary source tree. Check your changes against [32 synthetic Excel and Word cases](bridge/office_cases/README.md). To [report a bug](https://github.com/sparkleMing/qq-codex-agent/issues), use a made-up example and leave out real messages and credentials.

[![macOS tests](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml/badge.svg)](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml)
[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Independent community project, unaffiliated with Tencent or OpenAI. [MIT license](LICENSE) · [Third-party notices](NOTICE.md)
