# Office regression suite · 文档回归测试

32 个合成用例覆盖 Excel、Word、基础表、复杂表头、纵向合并、跨表引用、前导零、增删行及 A4 打印。仅生成样本不需要 QQ 群或模型调用。真实模型评估需要独立登录，会消耗额度。

Run from the repository root with the Codex desktop dependencies available. No QQ pairing or existing conversation is required.

```sh
./scripts/build.sh --lab
./tests/fixtures.sh
```

The second command prints a fresh lab directory. Set LAB to that exact absolute path. Keep it private. An interrupted live run can leave an authentication symlink, generated documents and logs in the lab.

The next commands are optional. They **use your Codex quota**. Sign in with `./qq-agent login` after installation. Do not use production data. To try one case in a fresh lab, run `python3 bridge/office_cases/live.py "$LAB" --live X01`. To evaluate all cases, start with a separate fresh lab and run the following in a shell.

```sh
cd bridge/office_cases
python3 live.py "$LAB" --workers 2 --live $(python3 -c 'from live import cases; print(*dict(cases()))')
python3 reprint.py "$LAB"
"$HOME/.cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin/python3" audit.py "$LAB"
```

This exercises the real Codex turn and attachment selection. It stops before QQ delivery. The scorer expects all 32 results. Inspect scores.json and rendered pages manually. Strict style differences may be visually equivalent, and text checks cannot prove that no content was clipped.
