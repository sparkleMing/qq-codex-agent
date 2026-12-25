# Security and privacy · 安全与隐私

## 适用范围

仅在知情同意的可信小群运行。默认开启全群使用、普通消息留存、Shell 公网访问和上下线通知。新进群的成员也可以调用。请按 [QQ 机器人运营规范](https://bot.q.qq.com/wiki/business/) 核对成员许可、第三方数据处理和删除要求。群主打开权限不能替代成员许可。

收到的消息和文件会按发送人在 Mac 上保存。@ 时，当前请求、本人尚未处理的普通消息及文件路径会交给 Codex，相关内容可能发送至 OpenAI。回复和附件对全群可见。请勿发送身份、财务、医疗或保密材料。停服不会自动清除数据。参见[设置和清理](docs/setup.zh-CN.md)。

## Threat model

Use only in a trusted group. A new member inherits access. The host pays for model usage. There is no per-member spending limit, disk quota, automatic expiry or built-in consent registry. Verify your own provider and QQ permissions before connecting. Avoid public groups and untrusted documents.

- **Host processes** — the gateway, Codex App Server and login run under the macOS operator's account. Credentials are stored in files. The operator can inspect all local sessions. Restrict access to the Mac and its backups.
- **Tool calls** — the macOS Codex profile restricts shell tools to a member workspace and selected read-only resources. Shell variables are explicitly set. Public web access is enabled through a managed proxy. A malicious prompt or document could send data to an external service. Session separation and instructions cannot guarantee confidentiality. For stronger isolation use a dedicated host or VM.
- **Intake and delivery** — messages received from QQ can include other people's information. Only content for the sender is selected automatically. All replies and selected output files go to the original group. File checks cannot guarantee that a generated document is safe or correct.
- **Controls** — before pairing, or after stopping, use `./qq-agent configure --group off --history off --public off --presence off` to restrict access. Changes affect future work. See [data management](docs/setup.md#data-management) for cleanup. Review [Tencent's rules](https://bot.q.qq.com/wiki/business/) on consent, third parties and deletion.

## Reporting

For a suspected leak, stop the agent, revoke affected credentials and follow applicable incident reporting duties. Use GitHub's private vulnerability reporting option if available, or contact the maintainer privately via their profile. Never post logs, QR codes, pairing codes, group identifiers, real attachments or credentials in public issues. Use synthetic examples.
