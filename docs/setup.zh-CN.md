<p align="center">
  🌐 &nbsp; <strong>简体中文</strong> &nbsp; | &nbsp; <a href="./setup.md">English</a>
</p>

# 从零搭建 QQ 群 Codex 机器人

[返回首页](../README.md)

适用范围为一台 Mac、一个机器人、一个可信群。请使用独立的机器人凭据。不要让两个程序同时连接同一个 AppID。

## 1. 准备 Mac

在终端运行以下检查。缺少 Xcode 命令行工具时运行 `xcode-select --install`，等待安装完成。

```sh
xcode-select -p
go version
python3 --version
node --version
codex --version
```

- 安装 [Go](https://go.dev/dl/) 1.25.8 或能自动下载该工具链的 Go 版本。首次构建需联网获取上游源码、工具链和模块。
- 安装 [Python](https://www.python.org/downloads/macos/) 3.11+ 和 [Node.js](https://nodejs.org/) 22.4+。推荐 Node 22 最新补丁版本或更新的 LTS。配对使用内置 WebSocket。
- 安装 [OpenAI Codex CLI](https://github.com/openai/codex)。可用 `npm install -g @openai/codex`。参考验证版本为 0.180.0。其他版本需要支持 App Server、命名权限配置和技能。
- 完整办公能力依赖本机 [Codex 桌面端](https://openai.com/codex/) 提供的运行时。在桌面端先尝试创建并预览一个 Excel 和 Word 文件。执行 `./qq-agent doctor` 检查本机依赖。出现缺失提示时，文字聊天仍可尝试，预览和文件能力会受限。无需安装 Microsoft Office。

## 2. 构建并登录

```sh
git clone https://github.com/sparkleMing/qq-codex-agent.git
cd qq-codex-agent
./qq-agent doctor
./qq-agent install
./qq-agent login
```

安装将文件写入 `~/.qq-codex-agent/`，不会启动连接。登录跟随 Codex 提示操作。这个服务使用独立的文件登录目录，不能仅凭桌面端登录判断已准备好。不要用 sudo，也不要把账号文件复制进仓库。

## 3. 创建 QQ 机器人

1. 打开 [QQ 开放平台](https://q.qq.com/)，按页面提示登录，进入「我的机器人」并创建。使用自定义服务时可以跳过预设 AI 服务。
2. 在「服务范围」中确认该群可以添加，按要求填写隐私协议。个人主体请核对当前可用范围。参考[腾讯接入指南](https://bot.q.qq.com/wiki/)。
3. 在「开发设置」中选择「事件订阅与回调地址」→ **WebSocket**。记下 AppID 和 AppSecret，保密保存，勿发送到 QQ 群或 GitHub。
4. 邀请机器人进群。先告知成员数据用途并取得同意。在最新版手机 QQ 里由群主从群成员列表点开机器人，进入群权限设置，选择「获取全部消息」和「允许主动发送」。无需授予群管理员。客户端不同版本名称可能有差异。
5. 全量权限用于先发文件再 @。主动发言权限用于上下线通知。如果只授权 @ 消息，机器人无法取得之前单独发的普通文件。参见[全量事件](https://bot.q.qq.com/wiki/develop/api-v2/autogen/event/group_message_create.html)和[消息限制](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html)。

## 4. 核对默认权限，完成配对

| 本机开关 | 首次安装 | 关闭后的效果 |
| --- | --- | --- |
| `--group` | on | 仅配对者能使用，不再接收其他成员材料 |
| `--history` | on | 忽略未 @ 消息与附件。已接收的历史不自动删除 |
| `--public` | on | 关闭沙箱内 Shell 的公网访问，QQ 连接与模型请求仍需联网 |
| `--presence` | on | 停止上下线通知 |

所有开关均只影响当前安装。请在配对前阅读[安全说明](../SECURITY.md)。只在所有人了解存储、云处理和公网访问风险的群使用默认设置。

```sh
./qq-agent pair
```

1. 扫码创建并加入普通群时直接回车，使用正式网关。仅在明确配置旧版沙箱群时选择 1。
2. 按提示输入 AppID 和 AppSecret。输入密钥时没有回显。
3. 看到配对码后，在三分钟内在目标群从成员列表选中机器人，发送 `@助手 配对 终端显示的12位码`。实际发送时替换名称和码。配对期间没有群内回复。
4. 核实是本人刚发的消息，再回终端输入 `y`。这会保存配对、启动服务并设置登录自启。启用主动发言后可能立即在群里看到上线通知。

## 5. 验收

- 运行 `./qq-agent status`，核对服务状态、接收范围和实际收件计数。
- 发一张无敏感信息的测试表，稍后另发 `@助手 把 B2 改成 15，格式别动，发回 Excel`。检查原件和成品。
- 让另一位已知情的成员发送不同的文件并分别追问。用 `@助手 /new` 单独重开自己的会话。
- 群里单独发普通消息不应产生模型回复。机器人只会看到在线期间 QQ 实际下发的内容。

## 日常操作

以下命令均在仓库根目录执行。

```sh
./qq-agent status
./qq-agent stop
./qq-agent configure --presence off --public off
./qq-agent start
```

更改策略前先停服务。可单独调整任意开关，未指定项保持原值。升级时先停止，再执行 `git pull --ff-only`、`./qq-agent install`、`./qq-agent start`。原配对和本机开关保留。切换 Node 或 Codex 安装位置后也应重新安装。

## 数据管理

- 凭据保存在 `~/.qq-codex-agent/state/` 和 `codex-home/`，访问依赖当前 macOS 用户的文件权限。服务日志在 `logs/`。
- 消息、原始附件、模型会话和成品在 `group-data/` 中按成员和会话存储。成员目录中的 `current-work/output/` 指向当前成品。没有自动过期清理。
- `/new` 仅切换工作区。清理所有成员的本地工作区时，先运行 `./qq-agent stop`，再运行 `./qq-agent purge`，仔细查看提示。确认后不可恢复。该命令保留登录、配对和日志，无法删除群内已发内容或服务商保存的数据。
- 卸载时先停止服务并确认取消自启。确认不再需要资料后，在访达中删除 `~/.qq-codex-agent/` 和项目目录。服务终止时按照平台规则及时清理数据和备份，必要时撤销凭据。

## 排查

| 现象 | 检查 |
| --- | --- |
| 配对超时 | 确认选对网关、WebSocket、AppID 和目标群。使用真正的 @，不要手输昵称。检查是否有另一个客户端连接同一机器人 |
| 可以聊天却找不到文件 | 检查全量权限及本地 history 开关，查看普通消息和成功保存附件计数。确认是同一个人在同一会话中刚发的文件，重发已过期文件 |
| 无上线提示 | 确认群主允许主动发送且 presence 开启。单纯锁屏不会触发系统睡眠 |
| 文件预览失败 | 重跑 doctor。运行时和技能缓存路径可能随 Codex 版本变化，检查 [本机验证](../CONTRIBUTING.md) |
| 机器人在线但不回答 | 检查 Codex 登录、额度、macOS 后台权限和 `logs/service.log`。勿公开粘贴真实日志。每个请求约 55 分钟超时，离线期间请在恢复后重发 |

输入附件单个最多 100 MiB。输出文件单个最多 200 MiB，图片直接显示上限为 20 MiB。实际可发数量、类型和大小还受 QQ 限制。
