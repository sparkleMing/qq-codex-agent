<p align="center">
  🌐 &nbsp; <strong>简体中文</strong> &nbsp; | &nbsp; <a href="./README.en.md">English</a>
</p>

# QQ Codex Agent

> “这表怎么一打印就两张纸？第二张就一个备注栏。”

如果你下意识想回“发我看看”，你大概也是家里那个负责修 Excel 的人。

**QQ Codex Agent** 把 Mac 上的 [OpenAI Codex CLI](https://github.com/openai/codex) 接到 QQ 群机器人。家里人照常往群里发文件，只是这回可以直接 @ 机器人。改好的文件会发回群里，他们用手机就能打开。

[安装与 QQ 配置](docs/setup.zh-CN.md) · [权限和隐私](SECURITY.md) · [开发与测试](CONTRIBUTING.md)

## 比如，爸已经到打印店了

> **爸**　📎 `送货单.xlsx`
>
> **爸**　`@助手` 这张单子帮我排到一张 A4 上，字别太小。给我个 PDF，我发给店员。
>
> **助手**　`@爸` 横过来刚好一张。备注里最长的那句分了两行，没截掉。Excel 也给你留了一份，下次可以接着填。<br>
> 📎 `送货单.pdf`　📎 `送货单-打印版.xlsx`
>
> **爸**　`@助手` 等下，底下再空两行，得让人签字。

最后这句就够了，不用再传一遍表。就算中间有人发了别的文件，爸爸接着改的还是自己的送货单。

机器人用 LibreOffice 做打印预览，和 Microsoft Office 的分页可能略有差别，打印前记得核对数字和页数。

## 群里还可以这么问

- 发一份排班表，“`@助手` 周六早班和晚班那两个人对调一下，颜色跟人走，行高列宽别动。”
- 发两版 Word 合同模板，“`@助手` 对一下这两份。除了日期，哪些地方改过？把原话并排放，标上条款号。”
- 发一张手写采购单，“`@助手` 帮我录成 Excel。看不清的数先空着，标黄，我自己补。”

也可以直接问问题、查公开资料、做 PPT 或生成图片。文档和绘图能力取决于 Mac 上安装的工具和账号权限。

## 谁能看到什么？

每个群成员有自己的 Codex 会话、历史和工作目录。发 `@助手 新会话` 或 `@助手 /new`，只重开自己的会话。旧文件仍在 Mac 上，清理方法见[数据管理](docs/setup.zh-CN.md#数据管理)。

> [!IMPORTANT]
> **群里所有人都能看到回复和附件。** 默认情况下，新老成员都能用你的 Codex 额度。机器人会把收到的普通消息和文件也保存在 Mac 上，只有被 @ 才调用模型。相关内容可能交给 OpenAI 处理，沙箱里的工具也能访问公网，资料有外传风险。请先取得成员同意，确认平台及账号条款允许，只在可信群使用。

## 在 Mac 上搭一个

准备一台登录后能保持唤醒的 Mac。机器人用 QQ 官方 WebSocket 接收消息，无需公网 IP。睡眠期间可能漏收消息，恢复上线后请重发。

1. 按[安装教程](docs/setup.zh-CN.md)准备 Xcode 命令行工具、Go、Python 3.11+、Node.js 22.4+ 和 Codex CLI。完整的 Office 功能还需要本机 Codex 桌面端的文档技能和运行时。
2. 在 [QQ 开放平台](https://q.qq.com/) 创建机器人，选择 WebSocket，加入目标群。群主打开「获取全部消息」才能先发文件、稍后再 @。打开「允许主动发送」可收到上下线通知。
3. 在终端运行以下命令，按提示登录，再从群成员列表选中机器人，@ 它发送配对码。最后回到终端确认。

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
./qq-agent pair
```

<details>
<summary>只想自己试试，或者不想保存普通消息？</summary>

在配对前运行下面的命令，只允许配对者使用，忽略未 @ 的消息和文件，并关闭 Shell 公网访问和上下线通知。已配对的服务先执行 `./qq-agent stop`，改完后执行 `./qq-agent start`。

```sh
./qq-agent configure --group off --history off --public off --presence off
```

每个开关都能单独改回 `on`。关闭留存不会删除已保存的材料。机器人只能用 QQ 实际投递的附件，无法翻查整个群文件库。

</details>

## 开发与测试

项目沿用 [cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5) 的 QQ 网关和 Codex App Server 适配器。[构建补丁](patches/cc-connect-v1.5.5.patch)只应用到临时源码目录。想检查改动会不会破坏表格格式，可以跑 [32 个 Excel 和 Word 合成用例](bridge/office_cases/README.md)。遇到问题请[提交 Issue](https://github.com/sparkleMing/qq-codex-agent/issues)，用虚构数据复现，别贴真实群聊或凭据。

[![macOS tests](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml/badge.svg)](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml)
[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

独立社区项目，与腾讯、OpenAI 无官方隶属关系。[MIT 许可证](LICENSE) · [第三方说明](NOTICE.md)
