#!/usr/bin/env python3
"""Local-only operator commands for the macOS LaunchAgent."""
import argparse, shutil
import getpass, json, os, plistlib, re, subprocess, sys, tempfile, time
from pathlib import Path

os.umask(0o077)
root = Path(__file__).resolve().parent
home = Path.home()
label = "io.github.sparkleming.qq-codex-agent"
domain = "gui/" + str(os.getuid())
target = domain + "/" + label
plist = home / "Library/LaunchAgents" / f"{label}.plist"
private = root / "state/account.json"
allowed = root / "state/allowed"
log = root / "logs/service.log"
node = root / "bin/node"
binary = root / "bin/qq-agent"
env = {
    "HOME": str(home),
    "USER": home.name,
    "LANG": "en_US.UTF-8",
    "PATH": "/usr/bin:/bin:/usr/sbin:/sbin",
    "SHELL": "/bin/zsh",
}


def save(path, data):
    with tempfile.NamedTemporaryFile("wb", dir=path.parent, delete=False) as f:
        f.write(data if isinstance(data, bytes) else data.encode())
    os.replace(f.name, path)


def launch(*args):
    return subprocess.run(["/bin/launchctl", *args], capture_output=True, env=env)


def loaded():
    return launch("print", target).returncode == 0


def stop():
    if loaded():
        if launch("bootout", target).returncode:
            sys.exit("未能停止服务，请检查当前登录用户。")
        for i in range(30):
            if not loaded():
                break
            time.sleep(0.2)
        if loaded():
            sys.exit("Service is still running.")


def job():
    return plistlib.dumps(
        dict(
            Label=label,
            ProgramArguments=[sys.executable, str(root / "manage.py"), "serve"],
            WorkingDirectory=str(root),
            RunAtLoad=True,
            KeepAlive=True,
            ThrottleInterval=60,
            ProcessType="Background",
            Umask=0o077,
            StandardOutPath=str(log),
            StandardErrorPath=str(log),
        )
    )


def validate(account):
    for key, pattern in [
        ("id", r"[0-9]{4,32}"),
        ("secret", r"[!-~]{8,512}"),
        ("member", r"[\w-]{1,160}"),
        ("group", r"[\w-]{1,160}"),
    ]:
        if not re.fullmatch(pattern, account.get(key, ""), flags=re.ASCII):
            sys.exit("本地配置不完整，请重新配对。")
    if type(account.get("sandbox")) is not bool:
        sys.exit("缺少连接环境。")
    return "qqbot:" + account["group"] + ":" + account["member"]


def serve():
    a = json.loads(private.read_text())
    if allowed.read_text().strip() != validate(a):
        sys.exit("配置发生变化，请重新配对。")
    env["PATH"] = (
        str(root / "bin")
        + ":"
        + str(
            home / ".cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin"
        )
        + ":"
        + env["PATH"]
    )
    os.execve(binary, [str(binary)], env)


def status():
    show_settings()
    if not private.exists():
        print("尚未配对。请运行./qq-agent pair。")
        return
    info = launch("print", target)
    if info.returncode:
        print("已配对，服务已停止。")
        return
    if b"state = running" not in info.stdout:
        print("服务等待重试。请检查网络、登录项权限和 QQ 设置。")
        return
    print("群聊服务正在运行。仅处理配对群，按成员隔离会话。")
    if log.exists():
        with log.open("rb") as f:
            f.seek(max(0, log.stat().st_size - 2_000_000))
            lines = (
                f.read()
                .decode(errors="replace")
                .rsplit("group mode enabled", 1)[-1]
                .splitlines()
            )
        scopes = {
            "all": "获取群内全部消息",
            "only_mention": "仅获取 @ 机器人的消息",
            "mention_and_context": "@ 时附带上下文，不等于全量接收",
            "unknown": "腾讯未明确返回，以下方实收计数为准",
        }
        settings = [
            l.split("scope=")[-1].strip()
            for l in lines
            if "group receive scope" in l and "scope=" in l
        ]
        if settings:
            print("QQ 接收范围：", scopes.get(settings[-1], "待核对"))
        events = [l for l in lines if "paired group message" in l]
        ordinary = sum("mentioned=false" in l for l in events)
        print("近期实际收到的普通消息", ordinary, "条，@ 请求", len(events) - ordinary, "条。")
        downloaded = sum(
            int(n)
            for l in lines
            if "member attachments" in l
            for n in re.findall(r"downloaded=(\d+)", l)
        )
        print("成功保存附件", downloaded, "个。")
        caps = [x.split("stage=")[-1] for x in lines if "group delivery enabled" in x]
        if caps and caps[-1] in ("5", "50"):
            print("每次 @ 的本地回复上限", caps[-1], "条，含文字和附件。")
        sent = sum("group attachment sent" in l for l in lines)
        failed = sum("group attachment failed" in l for l in lines)
        answers = sum("group reply sent" in l and "stage=answer" in l for l in lines)
        print("文字回复", answers, "条，附件回传成功", sent, "个，失败", failed, "个。")
        mentions = sum("group mention sent" in l for l in lines)
        rejected = sum("group mention rejected" in l for l in lines)
        print("QQ 已接受带 @ 的回复", mentions, "条，因格式被拒而改发普通文字", rejected, "次。")
        if not ordinary:
            print("本次启动后暂未记录到普通消息。")
        if any(
            "group turn failed" in l or "group reply failed" in l for l in lines[-5:]
        ):
            print("最近有任务或回复失败，请查看本机服务日志。")


def start():
    require_login()
    plist.parent.mkdir(parents=True, exist_ok=True)
    if not private.exists():
        sys.exit("请先配对。")
    stop()
    save(plist, job())
    if log.exists() and log.stat().st_size > 3000000:
        log.write_bytes(b"")
    startpos = log.stat().st_size if log.exists() else 0
    if launch("bootstrap", domain, str(plist)).returncode:
        sys.exit("无法启动，请检查 macOS 登录项与后台活动权限。")
    for _ in range(40):
        time.sleep(0.5)
        if log.exists():
            with open(log, "rb") as f:
                f.seek(startpos)
                if b"gateway READY" in f.read():
                    print("已连接 QQ，并已配置登录自启。")
                    return
    print("尚未确认 QQ 网关连接，请检查网络和机器人设置。")
    status()


def pair():
    require_login()
    show_settings()
    flags = settings()
    if flags["group"]:
        print("全群成员（包括新成员）均可 @ 并使用你的 Codex 额度。")
    if flags["history"]:
        print("QQ 允许时，也会保存未 @ 的消息和文件，直至手动清理。")
    if flags["public"]:
        print("工具可以访问公网，本会话资料可能外传。")
    if flags["presence"]:
        print("QQ 允许时，会在群里主动通知上下线。")
    print("请先取得成员同意。群内可见全部回传结果。仅用于可信群。")
    if private.exists():
        if input("已配对，重新配对会先停止当前服务。继续请输入 YES：").strip() != "YES":
            return
        stop()
    print("请从 QQ 开放平台复制凭据。确认配对后自动启动，按上方策略保存消息和文件，相关内容可能提交给 OpenAI。")
    test = input("扫码创建、直接加群请按回车或输入 2（正式网关）。仅当旧后台明确配置了沙箱群时输入 1：").strip()
    if test not in ("", "1", "2"):
        sys.exit("选项无效。")
    print("已选择沙箱网关（仅限沙箱群）。" if test == "1" else "已选择正式网关（普通 QQ 群）。")
    app = input("AppID：").strip()
    secret = getpass.getpass("AppSecret（粘贴时不显示）：").strip()
    a = dict(id=app, secret=secret, sandbox=test == "1")
    validate(dict(a, group="pending", member="pending"))
    r = subprocess.run(
        [node, root / "bin/pair.mjs"],
        input=json.dumps(a),
        stdout=subprocess.PIPE,
        text=True,
        env=env,
    )
    if r.returncode:
        sys.exit("配对未完成，没有保存新凭据。")
    a.update(json.loads(r.stdout))
    key = validate(a)
    if input("收到配对请求。确认刚才是你在指定测试群发的，请输入 y 并回车：").strip().lower() != "y":
        sys.exit("已取消。")
    save(allowed, key + "\n")
    save(private, json.dumps(a))
    start()


settings_file = root / "state/settings.json"
auth_dir = root / "codex-home"


def require_login():
    if not (auth_dir / "auth.json").is_file():
        sys.exit(
            "Run ./qq-agent login first. This installation needs its own file-based login."
        )


def login():
    if loaded():
        sys.exit("Run ./qq-agent stop before changing login.")
    child = dict(
        env, CODEX_HOME=str(auth_dir), PATH=str(root / "bin") + ":" + env["PATH"]
    )
    subprocess.run(
        [root / "bin/codex", "-c", 'cli_auth_credentials_store="file"', "login"],
        env=child,
        check=True,
    )
    require_login()


def settings():
    data = json.loads(settings_file.read_text())
    if set(data) != {"group", "history", "public", "presence"} or not all(
        type(value) == bool for value in data.values()
    ):
        sys.exit("Invalid settings file.")
    return data


def show_settings():
    print("Local policy:", json.dumps(settings()))


def configure():
    parser = argparse.ArgumentParser(prog="./qq-agent configure")
    flags = {
        "group": "allow all paired group members",
        "history": "store ordinary messages and files before an @mention",
        "public": "let sandboxed tools access public sites (data may leave this Mac)",
        "presence": "send online/offline notices when QQ also permits them",
    }
    for flag, description in flags.items():
        parser.add_argument("--" + flag, choices=("on", "off"), help=description)
    opts = parser.parse_args(sys.argv[2:])
    if plist.exists():
        sys.exit("Run ./qq-agent stop first, then configure and start.")
    config = settings()
    for name, value in vars(opts).items():
        if value is not None:
            config[name] = value == "on"
    profile = (root / "sandbox.toml.in").read_text()
    if not config["public"]:
        rule = 'domains = { "*" = "allow" }'
        if profile.count("enabled = true") != 1 or profile.count(rule) != 1:
            sys.exit("Unexpected profile template")
        profile = profile.replace("enabled = true", "enabled = false").replace(rule, "")
    save(auth_dir / "profile.in", profile)
    save(settings_file, json.dumps(config))
    show_settings()


def purge():
    if plist.exists() or loaded():
        sys.exit("Stop the service before deleting any data.")
    path = root / "group-data"
    if not path.exists():
        print("No member workspaces.")
        return
    if path.is_symlink():
        sys.exit("Unexpected workspace link.")
    if (
        input(
            "Delete ALL members' local sessions, originals and outputs? Type DELETE ALL: "
        )
        != "DELETE ALL"
    ):
        sys.exit("Cancelled.")
    shutil.rmtree(path)
    print("Removed member workspaces. Credentials and service logs retained.")


def main():
    if root != home / ".qq-codex-agent":
        sys.exit("Use ./qq-agent install and the installed manager.")
    cmd = sys.argv[1] if len(sys.argv) > 1 else "status"
    if cmd == "configure":
        configure()
    elif cmd == "login":
        login()
    elif cmd == "purge":
        purge()
    elif cmd == "serve":
        serve()
    elif cmd == "pair":
        pair()
    elif cmd == "status":
        status()
    elif cmd == "start":
        start()
    elif cmd == "stop":
        stop()
        if plist.is_file() and plistlib.loads(plist.read_bytes()).get("Label") == label:
            plist.unlink()
        print("已停止并取消自启，保留本地配对和会话。")
    else:
        sys.exit("请选择 pair / start / stop / status。")


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        sys.exit("已取消。")
