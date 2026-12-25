package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	"testing"
	"time"
)

// Exercise the real macOS profile and Python dependencies with synthetic files.
// No model turn, access token, group message or QQ file upload is needed.
func TestLocalDeliverables(t *testing.T) {
	if os.Getenv("QQ_CHECK_DOCS") != "1" {
		t.Skip()
	}
	home, _ := os.UserHomeDir()
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	profile := sessionScope(filepath.Join(tmp, "generation"))
	testProfile(t, filepath.Join(tmp, "fixture"), profile, home)
	if err := os.MkdirAll(filepath.Join(profile.Work, "output"), 0700); err != nil {
		t.Fatal(err)
	}
	o, err := newOutbox(profile.Work)
	if err != nil {
		t.Fatal(err)
	}
	defer o.dir.Close()
	python := `import sys,os
from pathlib import Path
d=Path(sys.argv[1])
os.environ['TMPDIR']=str(Path.cwd())
from PIL import Image
import docx,openpyxl,pptx
from reportlab.pdfgen import canvas
from pypdf import PdfReader
Image.new("RGB",(16,16),"blue").save(d/"01.png")
w=openpyxl.Workbook()
w.active["A1"]="sample"
w.save(d/"02.xlsx")
doc=docx.Document()
doc.add_paragraph("sample")
doc.save(d/"03.docx")
slides=pptx.Presentation()
slides.slides.add_slide(slides.slide_layouts[0])
slides.save(d/"04.pptx")
pdf=canvas.Canvas(str(d/"05.pdf"))
pdf.drawString(50,500,"sample")
pdf.save()
assert openpyxl.load_workbook(d/"02.xlsx").active["A1"].value=="sample"
assert docx.Document(d/"03.docx").paragraphs[0].text=="sample"
assert len(pptx.Presentation(d/"04.pptx").slides)==1
assert len(PdfReader(d/"05.pdf").pages)==1
Image.open(d/"01.png").verify()`
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "codex", "sandbox", "-P", "qq-docs", "--", "python3", "-c", python, o.rel)
	cmd.Dir = profile.Work
	cmd.Env = []string{"HOME=" + home, "CODEX_HOME=" + profile.Home, "USER=" + filepath.Base(home), "PATH=" + filepath.Join(home, ".cache/codex-runtimes/codex-primary-runtime/dependencies/python/bin") + ":/usr/bin:/bin:/usr/sbin:/sbin"}
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sandbox file creation error %v: %s", err, b)
	}
	names, bad := o.list()
	if len(names) != 5 || bad != 0 {
		t.Fatal("bad files", names, bad)
	}
	for i, n := range names {
		f, k, _, err := o.open(n)
		if err != nil {
			t.Fatal(err)
		}
		f.Close()
		if (i == 0) != (k == 1) {
			t.Fatal("wrong media type")
		}
	}
}
