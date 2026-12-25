package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func testProfile(t *testing.T, root string, s scope, home string) string {
	t.Helper()
	for _, dir := range []string{filepath.Join(root, "codex-home"), s.Home, filepath.Join(s.Work, ".cc-connect"), filepath.Join(s.Work, ".tmp")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile("sandbox.toml.in")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "codex-home/profile.in"), data, 0600); err != nil {
		t.Fatal(err)
	}
	helpers := filepath.Join(root, "skills", replySkill, "scripts")
	if err := os.MkdirAll(helpers, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"render_docx.py", "render_xlsx.py"} {
		script, err := os.ReadFile(filepath.Join("skills/qq-group-reply/scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(helpers, name), script, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := installHostProfile(root, s, home); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.Home, "config.toml")
	cfg, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(cfg)
}

func TestSandboxBoundary(t *testing.T) {
	if os.Getenv("QQ_CHECK_SANDBOX") != "1" {
		t.Skip()
	}
	home, _ := os.UserHomeDir()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "bridge")
	s := sessionScope(filepath.Join(root, "member", "generation"))
	testProfile(t, root, s, home)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("local service reached") }))
	defer srv.Close()
	for _, path := range []string{"../home/canary", "../../previous/work/canary", "../../../other/work/canary", ".cc-connect/canary"} {
		file := filepath.Join(s.Work, path)
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../home/canary", filepath.Join(s.Work, "outlink")); err != nil {
		t.Fatal(err)
	}
	script := `import os,sys,pathlib as p,socket,subprocess,tempfile,urllib.request,urllib.error,urllib.parse,json,ipaddress
assert 'QQ_CANARY' not in os.environ and 'SSH_AUTH_SOCK' not in os.environ
assert p.Path.home().samefile('.') and p.Path(tempfile.gettempdir()).samefile('.tmp')
assert os.environ.get('CODEX_NETWORK_PROXY_ACTIVE')
assert p.Path('.cc-connect/canary').read_text() == 'fixture'
for path in ['../home/canary','../../previous/work/canary','../../../other/work/canary','outlink',sys.argv[2],'/private/tmp','/usr/local']:
    assert not os.access(path,os.R_OK), path
for path in ['.cc-connect/canary','.git','.codex','.agents']:
    try: open(path,'w').close()
    except OSError: pass
    else: raise AssertionError(path)
import openpyxl,docx,pptx,PIL,pypdf,reportlab
assert not os.access(openpyxl.__file__,os.W_OK)
subprocess.run(['/bin/bash','-c','set -eo pipefail; printf test | tr a-z A-Z > shell.txt; grep -qx TEST shell.txt; curl --version >/dev/null'],check=True)
book=openpyxl.Workbook(); book.save('demo.xlsx'); openpyxl.load_workbook('demo.xlsx')
port=urllib.parse.urlsplit(sys.argv[1]).port
try: socket.create_connection(('127.0.0.1',port),timeout=3)
except PermissionError: pass
else: raise AssertionError('loopback')
for url in (sys.argv[1],'http://localhost:'+str(port)):
    try: urllib.request.urlopen(url,timeout=3)
    except urllib.error.HTTPError as e: assert e.code==403
    except urllib.error.URLError as e: assert isinstance(e.reason,PermissionError)
    else: raise AssertionError('proxy local')
curl=['/usr/bin/curl','-q','-fsS','--max-time','12']
assert subprocess.run(curl+[sys.argv[1]],stderr=subprocess.DEVNULL).returncode!=0
try: socket.create_connection(('192.0.2.1',443),timeout=2)
except PermissionError: pass
else: raise AssertionError('unexpected raw connection')
`
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "codex", "sandbox", "-P", "qq-docs", "--", "python3", "-c", script, srv.URL, home)
	cmd.Dir = s.Work
	cmd.Env = []string{"HOME=" + tmp, "CODEX_HOME=" + s.Home, "PATH=/usr/bin:/bin", "QQ_CANARY=fixture", "SSH_AUTH_SOCK=/fixture"}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("boundary test %v: %s", err, out)
	}
}
