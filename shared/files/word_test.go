package files

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

func docx(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, body := range parts {
		f, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = f.Write([]byte(body))
	}
	_ = z.Close()
	return b.Bytes()
}

func TestWord(t *testing.T) {
	body := `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>Net pay </w:t></w:r><w:r><w:t>&amp; tax</w:t></w:r><w:del><w:r><w:delText>secret bonus</w:delText></w:r></w:del></w:p><w:p><w:r><w:t>Second</w:t></w:r></w:p></w:body></w:document>`
	text, behind, err := Word(docx(t, map[string]string{"word/document.xml": body}))
	if err != nil || text != "Net pay & tax\nSecond" || strings.Join(behind, ", ") != "deleted words" {
		t.Errorf("%q %v %v", text, behind, err)
	}
	_, behind, err = Word(docx(t, map[string]string{"word/document.xml": `<w:document xmlns:w="w"><w:t>Hi</w:t></w:document>`,
		"docProps/core.xml":  `<c:p xmlns:c="c" xmlns:dc="dc"><dc:creator>Priya Nair</dc:creator><c:lastModifiedBy>Tom</c:lastModifiedBy><c:revision>4</c:revision></c:p>`,
		"docProps/app.xml":   `<P><Company>Nair Design</Company></P>`,
		"word/comments.xml":  `<w:comments xmlns:w="w"><w:comment><w:t>too low?</w:t></w:comment><w:comment/></w:comments>`,
		"word/footnotes.xml": `<w:footnotes xmlns:w="w"><w:footnote/></w:footnotes>`,
		"word/header1.xml":   `<w:hdr xmlns:w="w"><w:t>Confidential</w:t></w:hdr>`}))
	if s := strings.Join(behind, ", "); err != nil || s != "author “Priya Nair”, last edited by “Tom”, company “Nair Design”, 2 comments, the header or footer" {
		t.Error(s, err)
	}
	for _, bad := range [][]byte{[]byte("%PDF"), docx(t, map[string]string{"a.txt": "x"}), docx(t, map[string]string{"word/document.xml": "<w><"})} {
		if _, _, err := Word(bad); err == nil {
			t.Error("no error")
		}
	}
}
