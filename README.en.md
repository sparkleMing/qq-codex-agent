<p align="center">
  🌐 &nbsp; <a href="./README.md">简体中文</a> &nbsp; | &nbsp; <strong>English</strong>
</p>

# QQ Codex Agent

**A self-hosted QQ group bot for macOS powered by [OpenAI Codex CLI](https://github.com/openai/codex).** Work with Excel, Word, PDF and PowerPoint files, or analyze, generate and edit images directly in QQ.

- **File exchange** — Send one or more files, then mention the bot with your request. It tags you in the group and returns text, images and editable files.
- **Per-member sessions** — Each member has a separate thread and workspace. Continue editing a previous result without uploading it again.
- **Local hosting** — One Mac connects to the [official QQ Bot API](https://bot.q.qq.com/wiki/) over an outbound WebSocket. No public IP is required. Only the host needs Codex.

[Setup guide](docs/setup.md) · [Security and privacy](SECURITY.md) · [Architecture and tests](CONTRIBUTING.md) · [Report an issue](https://github.com/sparkleMing/qq-codex-agent/issues)

## Features and examples

| Task | Example request | Expected output |
| --- | --- | --- |
| Image recognition | Turn this handwritten order into a spreadsheet. Leave unclear numbers blank and highlight those cells in yellow. | Excel workbook |
| Image generation | Make a landscape poster for a night bike ride. Leave the top right corner open for the date. | PNG image |
| Image editing | Make a portrait version of that poster and change the headlights to warm yellow. | Edited image |
| Excel | Insert three rows after row 10. Copy the formulas from above and keep the existing row heights, column widths and borders. | XLSX |
| Word | Compare these two contract templates. Put the changed clauses side by side and keep their clause numbers. | DOCX comparison table |
| PDF extraction | Combine the model numbers, unit prices and lead times from these three quotes. Include the source page for each row. | XLSX or CSV |
| PowerPoint | Turn this monthly report into five slides. On slide two, chart the sales trend using the attached workbook. | Editable PPTX |
| Print layout | The Notes column prints on a page of its own. Fit all columns across one A4 landscape page and send the workbook and a print preview. | XLSX and PDF |
| Questions and web research | Compare the weight and battery life of these two cameras. Link to the manufacturer’s specifications. | Text with sources |

Generating and editing images requires access to the Codex image tool. Full Office support depends on the host’s document skills and runtime. LibreOffice renders the print previews, so page breaks can differ from Microsoft Office.

## Quick start

Install Xcode Command Line Tools, Go, Python 3.11+, Node.js 22.4+ and Codex CLI on macOS. See the [host and QQ setup guide](docs/setup.md) for prerequisites.

> [!IMPORTANT]
> Use a trusted group with informed consent. By default, every member, including newcomers, can use the host’s Codex quota. Everyone sees the replies and files. The Mac also stores messages and attachments sent without a mention. Relevant content may go to OpenAI. Sandboxed shell tools have public network access and could disclose data. Check your account and platform terms and [review permissions](docs/setup.md#4-review-permissions-and-pair) before pairing.

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
```

1. Create a bot on the [QQ Open Platform](https://q.qq.com/), select WebSocket and invite it to the group.
2. The group owner must enable all-message delivery for files sent before a mention. Allow proactive messages to receive online and offline notices.
3. Run `./qq-agent pair` and enter the credentials when prompted. Mention the bot with the pairing code in the target group, then confirm in Terminal. Run `./qq-agent status` to check service status and message counts.

<details>
<summary>Trying it on your own?</summary>

After login and before pairing, use these settings to restrict access to the pairing member, ignore ordinary messages and attachments, and disable public shell networking and status notices.

```sh
./qq-agent configure --group off --history off --public off --presence off
```

Each flag can be turned back `on` separately. For a running installation, use `./qq-agent stop` before changing settings and `./qq-agent start` afterwards.

</details>

## Architecture and limits

- **Routing** — The Go service handles one paired group. It stores messages by sender. A mention starts or resumes that member’s Codex thread and adds their new material since the last successful turn. Each member’s requests run in order. Two members can run tasks concurrently.
- **Sessions and sandbox** — Each member has a separate workspace and Codex configuration. Shell tools include Python, Node.js and curl. They do not inherit your personal terminal environment. Send `@Helper /new` to start a new thread for yourself. Old data remains until [manually removed](docs/setup.md#data-management).
- **Delivery** — The bridge checks the files in a fresh output directory for each task. It can send multiple messages, images and attachments in sequence. Per-file limits are 100 MiB in and 200 MiB out. PNG and JPEG images up to 20 MiB display inline. Other supported formats arrive as files. QQ may impose tighter limits.
- **Availability** — The service starts at macOS login. It can use attachments delivered by QQ but cannot browse the group’s file archive. Resend missed requests after sleep or a network outage.

## Development and testing

The QQ gateway and Codex App Server adapter come from [cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5). The [build patch](patches/cc-connect-v1.5.5.patch) applies only to a temporary source tree. This project implements [member routing](bridge/group.go), [sandbox permissions](bridge/sandbox.toml.in), [document and image instructions](bridge/skills/qq-group-reply/SKILL.md) and [file delivery](bridge/group_delivery.go).

The [local test guide](CONTRIBUTING.md) covers installation, simulated pairing, sandbox checks and document rendering. An optional [suite of 32 synthetic Excel and Word cases](bridge/office_cases/README.md) tests formatting, formulas and pagination with a live model.

[![macOS tests](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml/badge.svg)](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml)
[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Independent community project, unaffiliated with Tencent or OpenAI. [MIT license](LICENSE) · [Third-party notices](NOTICE.md)
