<p align="center">
  🌐 &nbsp; <a href="./setup.zh-CN.md">简体中文</a> &nbsp; | &nbsp; <strong>English</strong>
</p>

# Set up a self-hosted QQ bot with Codex CLI on macOS

[Home](../README.en.md)

Use one Mac, one dedicated bot and one trusted QQ group. Avoid connecting two clients with the same AppID. The pairing prompts and some system notices are in Chinese.

## 1. Prepare the host

Install Xcode Command Line Tools with `xcode-select --install` if needed. Verify your tools.

```sh
xcode-select -p
go version
python3 --version
node --version
codex --version
```

- [Go](https://go.dev/dl/) 1.25.8 or a Go installation that can fetch that toolchain. The first build downloads source and modules.
- [Python](https://www.python.org/downloads/macos/) 3.11+ and [Node.js](https://nodejs.org/) 22.4+ with built-in WebSocket. Use a current patched LTS.
- [Codex CLI](https://github.com/openai/codex), e.g. `npm install -g @openai/codex`. Tested with 0.180.0. Other versions need App Server, named permission profiles and skills.
- Full Office support requires the local [Codex desktop](https://openai.com/codex/) runtime. Try creating and previewing a workbook and a Word file in Codex first. The doctor command lists missing dependencies. Text chat may work without the Office runtime. Microsoft Office is optional.

## 2. Install and sign in

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
```

Installation writes to `~/.qq-codex-agent/` without starting a service. Follow the Codex login prompts. The agent uses its own file-based login. Do not use sudo or put credentials in the checkout.

## 3. Configure QQ

1. Sign in to the [QQ Open Platform](https://q.qq.com/). Create a bot under 我的机器人. Skip the preset AI service when using this custom integration.
2. Check 服务范围 for your account's group eligibility and complete the privacy statement as required. See [Tencent's guide](https://bot.q.qq.com/wiki/).
3. Under 开发设置 → 事件订阅与回调地址, select **WebSocket**. Keep the AppID and AppSecret private.
4. Invite the bot to a trusted group after explaining the data flow and obtaining consent. In the latest mobile QQ app the group owner can select the bot in the member list and open 群权限. Enable 获取全部消息 (all messages) and 允许主动发送 (proactive messages). Bot admin rights are unnecessary.
5. [All-message delivery](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_message_create.html) allows separate file and mention messages. Proactive permission allows status announcements. [QQ's limits](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html) apply.

## 4. Review permissions and pair

| Flag | Fresh install | Effect when off |
| --- | --- | --- |
| `--group` | on | Only the pairing member can use the bot |
| `--history` | on | Discard ordinary messages and their files before storage. Old data remains |
| `--public` | on | Disable public networking for shell tools. QQ and model calls still use the internet |
| `--presence` | on | Suppress proactive status announcements |

Read [Security and privacy](../SECURITY.md) first. Keep the defaults only if all members understand the local storage, online model and outbound network risks.

```sh
./qq-agent pair
```

1. Press Enter for the production gateway for ordinary groups. Choose 1 only for a legacy sandbox group.
2. Enter the AppID and the hidden AppSecret.
3. Within three minutes, select the bot from the QQ mention picker. In the same message send the 12-character code from Terminal after the mention. No group reply is expected yet.
4. Confirm with `y` on the Mac only if you sent that request in the intended group. This saves the pairing, starts a LaunchAgent and enables login startup. QQ may immediately receive an online notice.

## 5. Test the workflow

Run `./qq-agent status` and inspect the connection, delivery scope and counters. Send a harmless workbook. In a second message ask `@Assistant Change B2 to 15 without changing formatting. Return the workbook.` Verify the result. Have another consenting member try a different file. Use `@Assistant /new` to reset only your own thread.

Ordinary messages should produce no model reply. Only events delivered by QQ while connected are available.

## Operate and upgrade

Run commands from the checkout. Stop before changing policy. Unspecified flags keep their previous values.

```sh
./qq-agent status
./qq-agent stop
./qq-agent configure --presence off --public off
./qq-agent start
```

To upgrade, stop the service, run `git pull --ff-only`, then `./qq-agent install` and `./qq-agent start`. This retains pairing and settings. Reinstall if the Node or Codex executable moves.

## Data management

- Credentials live in `~/.qq-codex-agent/state/` and `codex-home/` under your macOS file permissions. Logs are under `logs/`.
- Member sessions, messages, files and outputs remain in `group-data/` until manually removed. Each member's `current-work/output/` points to their latest session's results.
- `/new` switches sessions. To irreversibly erase **all members' local workspaces**, stop the service, run `./qq-agent purge` and confirm at the prompt. Credentials, pairing and logs remain. This cannot erase messages already sent to QQ or provider-held records.
- To uninstall, stop the service to remove its login item. After checking what you need to keep, remove `~/.qq-codex-agent/` and the checkout in Finder. Follow platform data deletion requirements when terminating service. Revoke credentials as appropriate.

## Troubleshooting

| Problem | Check |
| --- | --- |
| Pairing times out | Correct gateway and bot, WebSocket enabled, real mention selected, no competing connection |
| Missing file | Check all-message delivery, history setting and counters. Resend an expired attachment from the same member and session |
| Missing notice | Check proactive permission and presence. Locking the screen does not imply system sleep |
| Preview error | Run doctor and [local tests](../CONTRIBUTING.md). Desktop runtime paths may change between versions |
| Online without a reply | Check sign-in, quota, macOS background permissions and local service logs. Avoid posting logs publicly. Tasks time out after about 55 minutes. Resend missed requests after reconnecting |

Local per-file limits are 100 MiB inbound and 200 MiB outbound. Images up to 20 MiB can display inline. QQ may enforce tighter size, type or count limits.
