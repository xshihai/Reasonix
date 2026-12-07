package main

import (
	"strings"
	"testing"
)

func TestRichTextKeepsMixedMediaAndTables(t *testing.T) {
	input := `<p>说明 <b>加粗</b></p><img src="https://example.com/a.png" alt="图"><table><tr><td>单元格</td></tr></table><video controls><source src="https://example.com/a.mp4" type="video/mp4"></video>`
	got := richText(input)
	for _, want := range []string{
		"<p>", "<b>加粗</b>", `<img src="https://example.com/a.png" alt="图">`,
		"<table>", "<tr>", "<td>单元格</td>", "<video", `<source src="https://example.com/a.mp4"`, "</video>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("richText missing %q in %q", want, got)
		}
	}
}

func TestRichTextStripsScriptsAndUnsafeAttributes(t *testing.T) {
	input := `<p onclick="alert(1)">安全<script>alert(2)</script><img src="javascript:alert(3)" onerror="x"><a href="https://tapd.cn">链接</a></p>`
	got := richText(input)
	for _, bad := range []string{"<script", "onclick", "onerror", "javascript:"} {
		if strings.Contains(got, bad) {
			t.Fatalf("richText kept %q in %q", bad, got)
		}
	}
	if !strings.Contains(got, "安全") || !strings.Contains(got, `href="https://tapd.cn"`) {
		t.Fatalf("richText lost safe content: %q", got)
	}
}
