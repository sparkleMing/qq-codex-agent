<p align="center">
  🌐 &nbsp; <strong>简体中文</strong> &nbsp; | &nbsp; <a href="./README.en.md">English</a>
</p>

# QQ Codex Agent

**运行在 macOS 上的开源 QQ 群机器人。** 通过 [OpenAI Codex CLI](https://github.com/openai/codex) 处理 Excel、Word、PDF 和 PowerPoint 文件，支持图片识别、生成与编辑。

- **群内收发文件**　先发一份或多份材料，再 @ 机器人说明要求。它会在原群 @ 发起人，发回文字、图片和可编辑的文件。
- **每人独立会话**　按成员分开保存历史和工作文件。追问时可以接着改上一版，不用重新上传。
- **本机部署**　通过 [QQ 官方机器人 API](https://bot.q.qq.com/wiki/) 和 WebSocket 接入，无需公网 IP。只有部署者需要安装 Codex，其他成员直接用 QQ。

[安装与配对](docs/setup.zh-CN.md) · [权限和隐私](SECURITY.md) · [架构与测试](CONTRIBUTING.md) · [反馈问题](https://github.com/sparkleMing/qq-codex-agent/issues)

## 功能与示例

| 功能 | @ 机器人时的请求示例 | 预期输出 |
| --- | --- | --- |
| 图片识别 | 把这张手写采购单录成表，看不清的数字留空标黄。 | Excel 表格 |
| 图片生成 | 画一张夜骑活动海报，横版，右上角留给我放日期。 | PNG 图片 |
| 图片编辑 | 把刚才那张海报改成竖版，车灯换成暖黄色。 | 修改后的图片 |
| Excel 编辑 | 第 10 行后加三行，沿用上面的公式。别动原来的行高、列宽和边框。 | XLSX |
| Word 编辑 | 比较这两版合同模板，把改过的条款并排放，保留条款号。 | DOCX 对照表 |
| PDF 提取 | 把三份报价单里的型号、单价和交期合到一张表，标上来源页码。 | XLSX 或 CSV |
| PowerPoint | 用这份月报做五页汇报，第二页放销量趋势图，图表数据用我发的表格。 | 可编辑的 PPTX |
| 打印排版 | 备注栏单独跑到了第二张纸。改成 A4 横向，左右别拆页，发我表格和打印预览。 | XLSX 和 PDF |
| 问答与联网查询 | 查一下这两款相机的官方规格，只比较重量和续航，附上出处。 | 分条文字回复 |

图片生成和编辑需要账号支持 Codex 的图像工具。完整的 Office 处理和预览依赖本机文档技能与运行时。打印预览使用 LibreOffice，分页可能与 Microsoft Office 有差异。

## 快速开始

需要 macOS、Xcode 命令行工具、Go、Python 3.11+、Node.js 22.4+ 和 Codex CLI。首次安装请先看[环境准备与 QQ 开放平台配置](docs/setup.zh-CN.md)。

> [!IMPORTANT]
> 只在知情同意的可信群中使用。默认全群成员（含新成员）都能使用部署者的 Codex 额度，所有回复和附件全群可见。Mac 也会保存未 @ 的普通消息和文件，相关内容可能提交给 OpenAI。沙箱内的 Shell 默认可访问公网，存在资料外传风险。配对前请确认平台及账号条款允许，并按需[调整权限](docs/setup.zh-CN.md#4-核对默认权限完成配对)。

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
```

1. 在 [QQ 开放平台](https://q.qq.com/) 创建机器人，选择 WebSocket，加入目标群。
2. 群主开启「获取全部消息」，才能先单独发文件、再 @ 机器人。要接收上下线通知，还需开启「允许主动发送」。
3. 运行 `./qq-agent pair`，按提示输入凭据。在目标群 @ 机器人发送配对码，回到终端确认。用 `./qq-agent status` 查看服务状态和收件计数。

<details>
<summary>只想自己试用？</summary>

登录后、配对前运行以下命令。它会限制为仅配对者使用，忽略未 @ 的消息与附件，关闭 Shell 公网访问和上下线通知。

```sh
./qq-agent configure --group off --history off --public off --presence off
```

每个开关都可单独改回 `on`。已运行的服务先执行 `./qq-agent stop`，改完再执行 `./qq-agent start`。

</details>

## 工作原理与限制

- **消息路由**　Go 服务只处理一个配对群。普通消息按发件人保存，@ 时才启动或恢复该成员的 Codex 线程，补入此人上次成功处理以来的新材料。同一人的请求按顺序执行，最多同时处理两个人的任务。
- **会话与沙箱**　每个成员有独立的工作目录和 Codex 配置。Shell 可使用 Python、Node.js 和 curl，不继承个人终端环境变量。发送 `@助手 /new` 或 `@助手 新会话` 只重开本人的会话，旧数据需要[手动清理](docs/setup.zh-CN.md#数据管理)。
- **文件回传**　每次请求有单独的成品目录。程序检查文件后按顺序发送，支持多条文字、多张图片及多个附件。单个输入上限 100 MiB，输出上限 200 MiB。20 MiB 以内的 PNG 和 JPEG 按图片发送，其他受支持的格式按文件发送。QQ 可能另有限制。
- **在线状态**　macOS 登录后自动启动。机器人只能处理 QQ 实际投递的附件，无法遍历整个群文件库。睡眠或断网期间的消息可能需要重发。

## 开发与测试

本项目复用 [cc-connect v1.5.5](https://github.com/chenhg5/cc-connect/tree/v1.5.5) 的 QQ 网关和 Codex App Server 适配器。[构建补丁](patches/cc-connect-v1.5.5.patch)只应用到临时源码目录。群聊层负责[成员路由](bridge/group.go)、[权限配置](bridge/sandbox.toml.in)、[文档与图片处理规则](bridge/skills/qq-group-reply/SKILL.md)和[成品回传](bridge/group_delivery.go)。

[本地测试指南](CONTRIBUTING.md)覆盖安装、模拟配对、沙箱和文档渲染。另有 [32 个 Excel 和 Word 合成用例](bridge/office_cases/README.md)，可选用真实模型评估格式保留、公式和打印分页。

[![macOS tests](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml/badge.svg)](https://github.com/sparkleMing/qq-codex-agent/actions/workflows/test.yml)
[![MIT License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

独立社区项目，与腾讯、OpenAI 无官方隶属关系。[MIT 许可证](LICENSE) · [第三方说明](NOTICE.md)
