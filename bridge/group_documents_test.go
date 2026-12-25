package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDocumentVersions(t *testing.T) {
	host, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(host, ".codex/plugins/cache/openai-primary-runtime/documents")
	s := sessionScope(filepath.Join(host, "session"))
	for _, v := range []string{"26.9.2", "26.10.1", "other"} {
		dir := filepath.Join(base, v, "skills/documents")
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		saveTestFile(t, dir, "SKILL.md", []byte("fixture"))
		grants, err := linkDocumentSkills(host, s, filepath.Join(host, "modules"))
		if err != nil {
			t.Fatal(err)
		}
		target, err := os.Readlink(filepath.Join(s.Home, "skills/documents"))
		public, publicErr := os.Readlink(filepath.Join(s.Work, ".cc-connect/skills/documents"))
		if publicErr != nil || public != target {
			t.Fatal("shell and native skill versions differ")
		}
		if err != nil || !strings.Contains(grants, target) || strings.Contains(target, "other") || v != "26.9.2" && !strings.Contains(target, "26.10.1") {
			t.Fatal("invalid skill version")
		}
	}
	if err := os.MkdirAll(filepath.Join(base, "26.11.1", "skills"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "26.9.2/skills/documents"), filepath.Join(base, "26.11.1/skills/documents")); err != nil {
		t.Fatal(err)
	}
	if _, err := installedSkill(host, "documents"); err == nil {
		t.Fatal("symlink accepted")
	}
}

func TestDocumentLinksStayLocal(t *testing.T) {
	host := t.TempDir()
	s := sessionScope(filepath.Join(host, "session"))
	local := filepath.Join(s.Work, "node_modules")
	if err := os.MkdirAll(local, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := linkDocumentSkills(host, s, "unused"); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(local); err != nil || !st.IsDir() {
		t.Fatal("replaced member dependencies")
	}
	s = sessionScope(filepath.Join(host, "other"))
	if err := os.MkdirAll(filepath.Join(s.Work, ".cc-connect"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(local, filepath.Join(s.Work, ".cc-connect/skills")); err != nil {
		t.Fatal(err)
	}
	if _, err := linkDocumentSkills(host, s, "unused"); err == nil {
		t.Fatal("followed unexpected link")
	}
}

func TestDocumentRuntime(t *testing.T) {
	if os.Getenv("QQ_CHECK_DOCS") != "1" {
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
	saveTestFile(t, s.Home, "canary", []byte("fixture"))
	saveTestFile(t, s.Work, "build.mjs", []byte(`
import fs from 'node:fs/promises';
import {SpreadsheetFile,Workbook,Presentation,PresentationFile} from '@oai/artifact-tool';
const wb=Workbook.create(), sh=wb.worksheets.add('Demo');
sh.getRange('A1:A2').values=[[5],[7]];
sh.getRange('A3').formulas=[['=SUM(A1:A2)']];
sh.getRange('B3').values=[['合计']];
await (await SpreadsheetFile.exportXlsx(wb)).save('test.xlsx');
if(sh.getRange('A3').values[0][0]!==12)throw Error('formula');
const png=await wb.render({sheetName:'Demo',range:'A1:B3',scale:1,format:'png'});
await fs.writeFile('sheet.png',new Uint8Array(await png.arrayBuffer()));
const deck=Presentation.create({slideSize:{width:480,height:240}});
const slide=deck.slides.add();
slide.shapes.add({geometry:'textbox',position:{left:50,top:70,width:340,height:90}}).text='演示文稿 Test';
await (await PresentationFile.exportPptx(deck)).save('test.pptx');
const preview=await deck.export({slide,format:'png',scale:1});
await fs.writeFile('slide.png',new Uint8Array(await preview.arrayBuffer()));
`))
	const script = `import os,subprocess
from pathlib import Path
import docx,openpyxl,pptx,pypdf
from PIL import Image
skills=Path(os.environ['QQ_SKILLS'])
images=Path(os.environ['QQ_GENERATED_IMAGES'])
for name in ['documents','spreadsheets','presentations','pdf']:
    skill=skills/name/'SKILL.md'
    assert skill.read_text() and not os.access(skill,os.W_OK), name
    assert not os.access(skill.resolve().parents[1]/'excel-live-control/SKILL.md',os.R_OK)
assert not os.access('../home/canary',os.R_OK)
assert not os.access('../home/config.toml',os.R_OK)
assert not os.access(skills,os.W_OK)
assert not os.access('node_modules',os.W_OK)
assert not os.access(os.environ['RUNTIME_NODE_MODULES'],os.W_OK)
assert not os.access(images,os.W_OK) and os.access(images,os.R_OK)
assert not os.access('/private/tmp',os.W_OK)
doc=docx.Document()
doc.add_paragraph('中文测试 ABC')
doc.save('report.docx')
subprocess.run(['render_docx.py','report.docx','--output_dir','pages','--width','520','--height','680','--emit_pdf'],check=True,timeout=35)
pdf=pypdf.PdfReader('pages/report.pdf')
assert '中文测试' in pdf.pages[0].extract_text(),repr(pdf.pages[0].extract_text())
subprocess.run(['node','build.mjs'],check=True,timeout=45)
assert openpyxl.load_workbook('test.xlsx')['Demo']['A3'].value=='=SUM(A1:A2)'
subprocess.run(['render_xlsx.py','test.xlsx','--output_dir','print','--width','720'],check=True,timeout=45)
pages=pypdf.PdfReader('print/test.pdf').pages
assert len(pages)==1 and '合计' in pages[0].extract_text() and '12' in pages[0].extract_text()
assert pptx.Presentation('test.pptx').slides[0].shapes[0].text=='演示文稿 Test'
for file in ['sheet.png','slide.png','pages/page-1.png','print/page-1.png']:
    im=Image.open(file)
    assert im.convert('L').getextrema()[0]<180
`
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "codex", "sandbox", "-P", "qq-docs", "--", "python3", "-c", script)
	cmd.Dir = s.Work
	cmd.Env = []string{"HOME=" + tmp, "CODEX_HOME=" + s.Home, "PATH=/usr/bin:/bin"}
	if out, err := cmd.CombinedOutput(); err != nil {
		if len(out) > 1800 {
			out = out[len(out)-1800:]
		}
		t.Fatalf("document sandbox %v: %s", err, out)
	}
}
