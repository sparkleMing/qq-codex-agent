<p align="center">
  🌐 &nbsp; <a href="./README.md">简体中文</a> &nbsp; | &nbsp; <strong>English</strong>
</p>

# QQ Codex Agent · A self-hosted QQ group bot for documents

[Setup guide](docs/setup.md) · [Security and privacy](SECURITY.md) · [Contributing](CONTRIBUTING.md)

[![macOS tests](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml/badge.svg)](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml)
[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![QQ Bot API v2](https://img.shields.io/badge/QQ_Bot-API_v2-1685ff)](https://bot.q.qq.com/wiki/)

Run **OpenAI Codex CLI** on a Mac and connect it to a QQ group through the official QQ Bot API. Members can drop in an Excel workbook, mention the bot later, and get an editable file back in the same chat. They only need QQ.

### What happens when two people send files at once?

An example conversation in a single group follows.

| Sender | Message |
| --- | --- |
| Lin | 📎 Store survey.xlsx |
| Yun | 📎 Weekly report.docx |
| Lin | @Assistant Make this print on A4 without splitting columns across pages. Include a PDF proof. |
| Assistant | @Lin I used landscape and repeated the header on page two.<br>📎 Store survey - print.xlsx　📎 Proof.pdf |
| Yun | @Assistant Summarize my report in three points and keep the table. |
| Lin | @Assistant Leave two blank lines at the bottom for signatures. |

QQ Codex Agent associates files and follow-ups with the sender. Only a mention starts a model turn. Use `@Assistant /new` to start over without interrupting another member.

## Features

- **Excel and Word editing** — update values, insert rows and preserve existing styles. The included skill treats “no formatting changes” as covering row heights, column widths and wrapping. It asks for clarification when constraints conflict.
- **Print layout** — fit wide tables to one page across, paginate vertically and repeat headers. The skill asks Codex to render the actual document and inspect page breaks before delivery.
- **PDF, PowerPoint and images** — summarize PDFs, prepare slides and generate or edit images when supported by the installed runtime and account. One task can send multiple messages and attachments.
- **Per-member sessions** — separate working directories, history and Codex threads. Sandboxed shell commands can use Python, Node.js and curl. Reasoning effort defaults to Medium.
- **macOS hosting** — an outbound WebSocket connection needs no public IP. A LaunchAgent starts at login and can post sleep and wake notifications.

## Quick start

Use macOS with Xcode Command Line Tools, Go, Python 3.11+, Node.js 22.4+ and a compatible Codex CLI. Full Office support relies on the local Codex desktop runtime and document skills. Read the **[step-by-step QQ setup guide](docs/setup.md)** before pairing.

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
./qq-agent pair
```

Create a bot on the [QQ Open Platform](https://q.qq.com/), select WebSocket and add it to a trusted group. The group owner must enable all-message delivery and proactive messages for the complete experience. Mention the bot with the pairing code, then confirm in Terminal.

> [!WARNING]
> **All features are on by default. Use a trusted group with informed consent.** Every member, including future members, can spend the operator's Codex quota. Ordinary messages and attachments are stored on the Mac. Relevant content may be processed by OpenAI. Shell tools can reach public sites and could disclose material. Everyone in the group sees replies and files. Check applicable account and platform terms.

For a narrower setup, run the following before pairing. It limits access to the pairing member, ignores ordinary messages and disables public shell networking and proactive notices.

```sh
./qq-agent configure --group off --history off --public off --presence off
```

## FAQ

**Does each member need Codex?** Only the host installs and signs in. Members have separate contexts. Their replies are still visible to the entire group.

**Can it search old QQ files?** It can use attachments delivered while online with the right permissions. There is no group drive crawler or guaranteed offline replay. Resend missing files.

**Does /new erase my data?** Previous sessions remain on disk until manually removed. See [data management](docs/setup.md#data-management).

**Will the printout match Office exactly?** LibreOffice previews can differ from Microsoft Office and printer drivers. Verify important values and final pagination. The project includes [32 synthetic Office test cases](bridge/office_cases/README.md).

## Credits and license

Built on the QQ gateway and Codex App Server adapter from [cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5). A [reviewable patch](patches/cc-connect-v1.5.5.patch) applies only in a disposable build tree. This project adds member-specific intake, sandbox profiles, document workflows and file delivery.

Independent community project. Tencent and OpenAI do not sponsor or endorse it. See [MIT](LICENSE) and [third-party notices](NOTICE.md).
