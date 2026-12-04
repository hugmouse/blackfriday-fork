package blackfriday

import (
	"bytes"
	"strings"
	"testing"
)

func TestScanLinkRefBoundsAndAngles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  string
	}{
		{"[0000000]:<", "<p>[0000000]:&lt;</p>\n"},
		{"[a]: <", "<p>[a]: &lt;</p>\n"},
		{"[a]: <>", "<p>[a]: &lt;&gt;</p>\n"},
		{"[a]: <unclosed", "<p>[a]: &lt;unclosed</p>\n"},
		{"[a]\n\n[a]: <https://example.com/> \"title\"\n", "<p><a href=\"https://example.com/\" title=\"title\">a</a></p>\n"},
		{"[a]\n\n[a]: <https://example.com/>\n", "<p><a href=\"https://example.com/\">a</a></p>\n"},
	}
	for _, tc := range tests {
		got := string(Run([]byte(tc.input)))
		if got != tc.want {
			t.Errorf("input %q: got %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestDefinitionListBoundsAndPrefix(t *testing.T) {
	t.Parallel()
	noPanic := []string{
		": \n\n0\n00",
		":\t\n\n0\n00",
		":\t\n\n\r\n$\x03",
		"whatever\n: foo\n\n[a]: [b]\n[b]: c",
		"text\n\n:item: **text**\ntext\n",
		"Term\n: Def\n\n ",
		"Term\n: Def\n\n   ",
	}
	for _, in := range noPanic {
		_ = Run([]byte(in))
	}

	got := string(Run([]byte("PREFIX\nMORE\nTERM\n: DEFINITION\n\nTAIL\n")))
	want := "<p>PREFIX\nMORE</p>\n\n<dl>\n<dt>TERM</dt>\n<dd>DEFINITION</dd>\n</dl>\n\n<p>TAIL</p>\n"
	if got != want {
		t.Errorf("prefix before dl: got %q, want %q", got, want)
	}
}

func TestXSSAttributeEscaping(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		flags HTMLFlags
		want  string
	}{
		{
			name:  "heading id",
			input: "# H {#x\" onclick=\"alert(1)}\n",
			want:  "<h1 id=\"x&#34; onclick=&#34;alert(1)\">H</h1>\n",
		},
		{
			name:  "heading id with html tag",
			input: "# H {#\"><img src=x onerror=alert(1)>}\n",
			want:  "<h1 id=\"&#34;&gt;&lt;img src=x onerror=alert(1)&gt;\">H</h1>\n",
		},
		{
			name:  "fenced code info",
			input: "```x\"><svg/onload=alert(1)>\ncode\n```\n",
			want:  "<pre><code class=\"language-x&#34;&gt;&lt;svg/onload=alert(1)&gt;\">code\n</code></pre>\n",
		},
		{
			name:  "fenced code info with skip html",
			input: "```x\"><svg/onload=alert(1)>\ncode\n```\n",
			flags: CommonHTMLFlags | SkipHTML,
			want:  "<pre><code class=\"language-x&#34;&gt;&lt;svg/onload=alert(1)&gt;\">code\n</code></pre>\n",
		},
		{
			name:  "toc custom heading id escaped",
			input: "# H {#x\" onclick=\"alert(1)}\n",
			flags: CommonHTMLFlags | TOC,
			want:  "<nav>\n\n<ul>\n<li><a href=\"#x&#34; onclick=&#34;alert(1)\">H</a></li>\n</ul>\n\n</nav>\n\n<h1 id=\"x&#34; onclick=&#34;alert(1)\">H</h1>\n",
		},
	}
	for _, tc := range tests {
		flags := tc.flags
		if flags == 0 {
			flags = CommonHTMLFlags
		}
		got := string(Run([]byte(tc.input), WithRenderer(NewHTMLRenderer(HTMLRendererParameters{Flags: flags}))))
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFootnoteAnchorPrefixEscaping(t *testing.T) {
	t.Parallel()
	input := "a[^x]\n\n[^x]: note\n"
	got := string(Run([]byte(input),
		WithExtensions(CommonExtensions|Footnotes),
		WithRenderer(NewHTMLRenderer(HTMLRendererParameters{
			Flags:                CommonHTMLFlags,
			FootnoteAnchorPrefix: `p" onclick="x`,
		})),
	))
	if strings.Contains(got, `p" onclick="x`) {
		t.Errorf("footnote prefix was not escaped: %q", got)
	}
	for _, want := range []string{
		`id="fnref:p&#34; onclick=&#34;xx"`,
		`id="fn:p&#34; onclick=&#34;xx"`,
	} {
		if n := strings.Count(got, want); n != 1 {
			t.Errorf("expected %q once, got %d in %q", want, n, got)
		}
	}
}

func TestTOCUniqueAndPrefixedHeadingIDs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		opts    []Option
		want    []string
		notWant []string
	}{
		{
			name:  "duplicate custom heading IDs",
			input: "# A {#dup}\n\n# B {#dup}\n",
			opts: []Option{
				WithExtensions(CommonExtensions),
				WithRenderer(NewHTMLRenderer(HTMLRendererParameters{Flags: CommonHTMLFlags | TOC})),
			},
			want: []string{
				`href="#dup"`,
				`href="#dup-1"`,
				`id="dup"`,
				`id="dup-1"`,
			},
		},
		{
			name:  "duplicate auto heading IDs",
			input: "# Same\n\n# Same\n",
			opts: []Option{
				WithExtensions(CommonExtensions | AutoHeadingIDs),
				WithRenderer(NewHTMLRenderer(HTMLRendererParameters{Flags: CommonHTMLFlags | TOC})),
			},
			want: []string{
				`href="#same"`,
				`href="#same-1"`,
				`id="same"`,
				`id="same-1"`,
			},
		},
		{
			name:  "heading ID prefix and suffix in TOC",
			input: "# One\n",
			opts: []Option{
				WithExtensions(CommonExtensions),
				WithRenderer(NewHTMLRenderer(HTMLRendererParameters{
					Flags:           CommonHTMLFlags | TOC,
					HeadingIDPrefix: "pre-",
					HeadingIDSuffix: "-suf",
				})),
			},
			want: []string{
				`href="#pre-toc_0-suf"`,
				`id="pre-toc_0-suf"`,
			},
			notWant: []string{`href="#toc_0"`},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := string(Run([]byte(tc.input), tc.opts...))
			for _, want := range tc.want {
				if n := strings.Count(got, want); n != 1 {
					t.Errorf("expected %q once, got %d in %q", want, n, got)
				}
			}
			for _, bad := range tc.notWant {
				if strings.Contains(got, bad) {
					t.Errorf("unexpected %q in %q", bad, got)
				}
			}
		})
	}
}

func TestAppendLanguageAttrStopsAtCRLF(t *testing.T) {
	t.Parallel()
	for _, info := range []string{"go\rrest", "go\nrest", "go rest"} {
		attrs := appendLanguageAttr(nil, []byte(info))
		if len(attrs) != 1 || attrs[0] != `class="language-go"` {
			t.Errorf("info %q: got %v, want class=%q", info, attrs, "language-go")
		}
	}
}

func TestRecursiveAndDuplicateFootnotes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name: "self-referential and duplicate footnotes",
			input: `testing footnotes.[^a]

test footnotes the second.[^b]

[^a]: This is the first note[^a].
[^b]: this is the second note.[^a]
`,
			want: `<p>testing footnotes.<sup class="footnote-ref" id="fnref:a"><a href="#fn:a">1</a></sup></p>

<p>test footnotes the second.<sup class="footnote-ref" id="fnref:b"><a href="#fn:b">2</a></sup></p>

<div class="footnotes">

<hr />

<ol>
<li id="fn:a">This is the first note<sup class="footnote-ref" id="fnref:a"><a href="#fn:a">1</a></sup>.</li>

<li id="fn:b">this is the second note.<sup class="footnote-ref" id="fnref:a"><a href="#fn:a">1</a></sup></li>
</ol>

</div>
`,
		},
		{
			name: "multi-paragraph footnote referencing another footnote",
			input: `Text.[^a]

[^a]: First para.

    Second para[^b].

[^b]: Target note.
`,
			want: `<p>Text.<sup class="footnote-ref" id="fnref:a"><a href="#fn:a">1</a></sup></p>

<div class="footnotes">

<hr />

<ol>
<li id="fn:a"><p>First para.</p>

<p>Second para<sup class="footnote-ref" id="fnref:b"><a href="#fn:b">2</a></sup>.</p></li>

<li id="fn:b">Target note.</li>
</ol>

</div>
`,
		},
	}
	for _, tc := range tests {
		got := string(Run([]byte(tc.input), WithExtensions(CommonExtensions|Footnotes)))
		if got != tc.want {
			t.Errorf("%s:\ngot:\n%s\nwant:\n%s", tc.name, got, tc.want)
		}
	}
}

func TestListFencedCodeWithLanguage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  string
	}{
		{
			input: "1. one\n\n    ```go\n    code\n    ```\n\n2. two\n",
			want:  "<ol>\n<li><p>one</p>\n\n<pre><code class=\"language-go\">code\n</code></pre></li>\n\n<li><p>two</p></li>\n</ol>\n",
		},
		{
			input: "- ```go\n  code\n  ```\n\n- two\n",
			want:  "<ul>\n<li>\n<pre><code class=\"language-go\">code\n</code></pre></li>\n\n<li><p>two</p></li>\n</ul>\n",
		},
		{
			input: "1. one\n\n    ~~~go\n    code\n    ~~~\n\n2. two\n",
			want:  "<ol>\n<li><p>one</p>\n\n<pre><code class=\"language-go\">code\n</code></pre></li>\n\n<li><p>two</p></li>\n</ol>\n",
		},
		{
			input: "1. one\n\n    ```\n    ```go\n    code\n    ```\n\n2. two\n",
			want:  "<ol>\n<li><p>one</p>\n\n<pre><code>```go\ncode\n</code></pre></li>\n\n<li><p>two</p></li>\n</ol>\n",
		},
	}
	for _, tc := range tests {
		got := string(Run([]byte(tc.input), WithExtensions(FencedCode)))
		if got != tc.want {
			t.Errorf("input %q:\ngot:  %q\nwant: %q", tc.input, got, tc.want)
		}
	}
}

func TestBalancedParensInLinksAndTitles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input string
		want  string
	}{
		{
			input: "[Anonymous](https://en.wikipedia.org/wiki/Anonymous_(group)).\n",
			want:  "<p><a href=\"https://en.wikipedia.org/wiki/Anonymous_(group)\">Anonymous</a>.</p>\n",
		},
		{
			input: "[some link](www.foo.com?param=(null))\n",
			want:  "<p><a href=\"www.foo.com?param=(null)\">some link</a></p>\n",
		},
		{
			input: "![foo with a title](/bar/ \"title with ()\"  )\n",
			want:  "<p><img src=\"/bar/\" alt=\"foo with a title\" title=\"title with ()\" /></p>\n",
		},
	}
	for _, tc := range tests {
		got := string(Run([]byte(tc.input)))
		if got != tc.want {
			t.Errorf("input %q: got %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestMiscEdgeCasesAndBounds(t *testing.T) {
	t.Parallel()
	// Smartypants unclosed '<' in document Title
	gotTitle := string(Run([]byte("hi"), WithRenderer(NewHTMLRenderer(HTMLRendererParameters{
		Flags: CommonHTMLFlags | CompletePage,
		Title: "a < b",
	}))))
	if !strings.Contains(gotTitle, "<title>a < b</title>") {
		t.Errorf("unexpected title output: %q", gotTitle)
	}

	// Empty slice bounds safety
	if isRelativeLink(nil) {
		t.Error("isRelativeLink(nil) should be false")
	}
	if ok, _ := findHTMLTagPos(nil, "a"); ok {
		t.Error("findHTMLTagPos(nil) should be false")
	}
	m := &Markdown{}
	if m.isHRule([]byte("   ")) {
		t.Error("isHRule(\"   \") should be false")
	}
	if m.listItem(nil, new(ListType)) != 0 {
		t.Error("listItem(nil) should return 0")
	}
	if !isRelativeLink([]byte("/foo")) {
		t.Error("isRelativeLink(/foo) should be true")
	}
	if isRelativeLink([]byte("http://example.com")) {
		t.Error("isRelativeLink(http://example.com) should be false")
	}
	if ok, _ := findHTMLTagPos([]byte(`<a href="x">`), "a"); !ok {
		t.Error("findHTMLTagPos should find an anchor tag")
	}
	p := New()
	p.doc = NewNode(Document)
	p.tip = p.doc
	p.renderParagraph(nil)
	p.renderParagraph([]byte("   "))

	// Missing '>' in tagLength must not emit raw unclosed HTMLSpan
	gotUnclosed := string(Run([]byte("<script")))
	if gotUnclosed != "<p>&lt;script</p>\n" {
		t.Errorf("unclosed tag: got %q", gotUnclosed)
	}

	// Titleblock at EOF without trailing newline
	gotTB := string(Run([]byte("% Some title"), WithExtensions(Titleblock)))
	if gotTB != "<h1 class=\"title\">Some title</h1>\n" {
		t.Errorf("titleblock without trailing newline: got %q", gotTB)
	}

	// Two-space hard line break with CRLF
	gotCRLF := string(Run([]byte("line1  \r\nline2\n")))
	if gotCRLF != "<p>line1<br />\nline2</p>\n" {
		t.Errorf("CRLF two-space line break: got %q", gotCRLF)
	}

	// Table header with trailing whitespace
	gotTable := string(Run([]byte("| A | B |   \n| --- | --- |\n| 1 | 2 |\n"), WithExtensions(Tables)))
	if !strings.Contains(gotTable, "<table>") || !strings.Contains(gotTable, "<th>A</th>") || !strings.Contains(gotTable, "<th>B</th>") {
		t.Errorf("table with trailing whitespace: got %q", gotTable)
	}

	// <details>/<summary> recognized as block HTML tags
	gotDetails := string(Run([]byte("<details><summary>Hi</summary>\n\nBody\n\n</details>\n")))
	if bytes.Contains([]byte(gotDetails), []byte("<p><details>")) {
		t.Errorf("<details> wrapped in <p>: %q", gotDetails)
	}
}

func FuzzNoPanicOrHang(f *testing.F) {
	seeds := []string{
		"",
		" ",
		"\n",
		"\r\n",
		"[0000000]:<",
		"[a]:",
		"[a]: <",
		"[a]: <>",
		"[a]: <\n>",
		"[a]: <http://x>",
		"[^]:",
		"[^a]:",
		"[^a]: ",
		"[^a]\n\n[^a]: [^a]",
		"[^a]\n\n[^a]:\n    para[^b]\n\n[^b]:\n    nested",
		": \n\n0\n00",
		":\t\n\n0\n00",
		"Term\n: Def\n\n ",
		"whatever\n: foo\n\n[a]: [b]\n[b]: c",
		"text\n\n:item: **text**\ntext\n",
		"> a\n>\n> b",
		">",
		"> ",
		"* ",
		"1. ",
		"1. a\n\n```go\ncode\n```\n\n2. b\n",
		"- ```go\n  code\n  ```\n\n- b\n",
		"# H {#x\" onclick=\"alert(1)}\n",
		"```x\"><svg/onload=alert(1)>\ncode\n```\n",
		"[x](http://example.com/(a))",
		"[x](<)",
		"[x](   )",
		"[x](url \"title (a)\")",
		"| a |\n| - |\n| b |\r\n",
		"|||\n|---|\n||",
		"% title",
		"% title\n% author\n",
		"<!-- comment -->",
		"<script",
		"<a ",
		"<div>\n\n*em*\n\n</div>",
		"<details><summary>hi</summary>\n\n*bold*\n\n</details>\n",
		"***a * b***",
		"*a*b*",
		"![alt]()",
	}
	for _, s := range seeds {
		f.Add([]byte(s), s)
	}

	allExt := CommonExtensions | Footnotes | Titleblock | HardLineBreak |
		NoEmptyLineBeforeBlock | AutoHeadingIDs |
		LaxHTMLBlocks | TabSizeEight
	allHTML := CommonHTMLFlags | CompletePage | TOC | SkipHTML | Safelink | NofollowLinks | NoreferrerLinks | NoopenerLinks | HrefTargetBlank | FootnoteReturnLinks

	f.Fuzz(func(t *testing.T, data []byte, meta string) {
		if len(data) > 2048 || len(meta) > 128 {
			return
		}
		_ = Run(data)
		_ = Run(data, WithExtensions(allExt), WithRenderer(NewHTMLRenderer(HTMLRendererParameters{
			Flags:                allHTML,
			AbsolutePrefix:       "/abs",
			HeadingIDPrefix:      meta,
			HeadingIDSuffix:      meta,
			FootnoteAnchorPrefix: meta,
			Title:                meta,
			CSS:                  meta,
			Icon:                 meta,
		})))
		_ = Run(data, WithNoExtensions())
	})
}
