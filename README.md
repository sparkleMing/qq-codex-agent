<p align="center">
  🌐 &nbsp; <strong>简体中文</strong> &nbsp; | &nbsp; <a href="./README.en.md">English</a>
</p>

# QQ Codex Agent · QQ 群 AI 办公助手

[安装与 QQ 配置](docs/setup.zh-CN.md) · [权限和隐私](SECURITY.md) · [开发与测试](CONTRIBUTING.md)

[![macOS tests](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml/badge.svg)](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml)
[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![QQ Bot API v2](https://img.shields.io/badge/QQ_Bot-API_v2-1685ff)](https://bot.q.qq.com/wiki/)

把 Mac 上的 **OpenAI Codex CLI** 接到 QQ 官方机器人。家人或同事在群里发一份 Excel，稍后 @ 机器人说怎么改，就能在原群收到可继续编辑的文件。群成员只需要 QQ。

### 一张太宽的表，怎么印到 A4 上？

下面是一段使用示例。两个人在同一个群里交错发消息。

| 发送人 | 群聊 |
| --- | --- |
| 小林 | 📎 门店测量表.xlsx |
| 阿芸 | 📎 周报草稿.docx |
| 小林 | @助手 这张表帮我排成 A4 打印，左右别拆开，给我一份 PDF 预览。 |
| 助手 | @小林 已改为横向，每页显示所有列，第二页重复表头。<br>📎 门店测量表-打印版.xlsx　📎 预览.pdf |
| 阿芸 | @助手 把刚才的周报整理成三点，保留原来的表格。 |
| 小林 | @助手 末尾再留两行手写签字。 |

**不需要引用文件或切换会话。** 机器人按发送人保存 QQ 实际投递的材料。只有 @ 才触发模型，追问会沿用这个人的会话。发送 `@助手 新会话` 或 `@助手 /new` 单独重开。

## 能处理什么

- **Excel 和 Word**　修改单元格、增删行、保留格式。遇到“不改格式”，技能要求连行高、列宽、换行也保留。有关键歧义时先追问。
- **打印排版**　默认按 A4 处理宽表，优先把所有列放在同一页宽度内，允许向下分页。技能要求用实际文件渲染并检查分页、截字和合并单元格。
- **PDF、PPT 和图片**　总结资料、制作演示文稿、生成或修改图片。可在同一次请求中返回文字、多张图片和多个文件。可用能力取决于本机运行时和账号。
- **日常问答与联网查询**　通过沙箱内的 Shell 使用 Python、Node.js 和 curl。默认推理强度为 Medium。
- **自托管**　通过 QQ 官方 WebSocket 接收消息，无需公网 IP。macOS 登录后自动运行，可在休眠和唤醒时通知群成员。

## 快速开始

需要 macOS、Xcode 命令行工具、Go、Python 3.11+、Node.js 22.4+ 和支持权限配置的 Codex CLI。完整文档功能还需要本机 Codex 桌面端的文档技能与运行时。首次使用请看 **[从创建 QQ 机器人到首次收件](docs/setup.zh-CN.md)**。

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
./qq-agent pair
```

在 [QQ 开放平台](https://q.qq.com/) 创建机器人，选择 WebSocket，将它加入一个可信群。群主打开「获取全部消息」和「允许主动发送」。按终端提示，在同一条群消息中 @ 机器人并发送配对码，再回到 Mac 确认。

> [!WARNING]
> **默认全功能开启，仅适合知情且可信的群。** 包括新成员在内的所有人都能消耗部署者的 Codex 额度。普通消息和附件也会保存在 Mac 上，相关内容可能提交给 OpenAI。Shell 可访问公网，存在资料外传风险。回复和成品全群可见。配对前请取得成员同意，并确认账号和平台条款允许你的用途。

可在配对前关掉部分功能。例如只允许配对者发送 @ 请求，关闭普通消息留存、Shell 公网访问和上下线通知。

```sh
./qq-agent configure --group off --history off --public off --presence off
```

## 常见问题

**每个人都要安装 Codex 吗？** 只需部署者在一台 Mac 上安装和登录。每位成员有独立线程、历史和工作目录。群聊本身是公开给群成员的，分开上下文不会让回复变成私信。

**能读取整个群文件库吗？** 只能处理机器人在线且有权限时收到的附件。看不到的文件需要重新发送。离线消息不保证补收。

**新会话会删掉旧文件吗？** 旧会话仍保存在本机，直到管理员手动清理。详见[数据管理](docs/setup.zh-CN.md#数据管理)。

**能保证打印效果吗？** 渲染器使用 LibreOffice，和 Microsoft Office、打印机驱动可能有差异。请核对关键数据和最终打印预览。项目提供 [32 个合成文档用例](bridge/office_cases/README.md)供复测。

## 实现与许可

基于 [cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5) 的 QQ 网关和 Codex App Server 适配器，扩展了按成员收件、沙箱配置、办公技能和成品回传。[构建补丁](patches/cc-connect-v1.5.5.patch)只应用到临时源码目录。

独立社区项目，与腾讯、OpenAI 无官方隶属关系。项目代码采用 [MIT](LICENSE) 许可。参见[第三方说明](NOTICE.md)。
