package kbimport

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ledongthuc/pdf"
)

const maxBytes = 12 << 20 // 12 MiB

var spaceCollapse = regexp.MustCompile(`[ \t\xA0]+`)

// ExtractText reads PDF / Word (.docx) / Markdown / plain text into UTF-8 content.
func ExtractText(filename string, r io.Reader) (title string, content string, err error) {
	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return "", "", err
	}
	if len(raw) > maxBytes {
		return "", "", fmt.Errorf("文件过大，请控制在 12MB 以内")
	}
	base := filepath.Base(filename)
	ext := strings.ToLower(filepath.Ext(base))
	title = strings.TrimSuffix(base, filepath.Ext(base))
	if title == "" {
		title = "未命名文档"
	}

	switch ext {
	case ".md", ".markdown", ".txt":
		content = strings.TrimSpace(string(raw))
	case ".pdf":
		content, err = extractPDF(raw)
	case ".docx":
		content, err = extractDOCX(raw)
	case ".doc":
		return "", "", fmt.Errorf("暂不支持旧版 .doc，请另存为 .docx / PDF / Markdown")
	default:
		return "", "", fmt.Errorf("不支持的格式：%s（支持 .pdf / .docx / .md / .txt）", ext)
	}
	if err != nil {
		return "", "", err
	}
	content = normalizeText(content)
	if content == "" {
		return "", "", fmt.Errorf("未能从文件中提取到文本内容")
	}
	if !utf8.ValidString(content) {
		content = strings.ToValidUTF8(content, "")
	}
	return title, content, nil
}

func extractPDF(raw []byte) (string, error) {
	reader, err := pdf.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", fmt.Errorf("PDF 解析失败：%w", err)
	}
	var b strings.Builder
	total := reader.NumPage()
	for i := 1; i <= total; i++ {
		page := reader.Page(i)
		if page.V.IsNull() {
			continue
		}
		text, err := page.GetPlainText(nil)
		if err != nil {
			continue
		}
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(text)
	}
	return b.String(), nil
}

func extractDOCX(raw []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", fmt.Errorf("Word 解析失败：不是有效的 .docx 文件")
	}
	var docFile *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			docFile = f
			break
		}
	}
	if docFile == nil {
		return "", fmt.Errorf("Word 解析失败：缺少 word/document.xml")
	}
	rc, err := docFile.Open()
	if err != nil {
		return "", fmt.Errorf("Word 解析失败：%w", err)
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		return "", err
	}
	return docxPlainText(data), nil
}

func docxPlainText(xmlBytes []byte) string {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "t", "instrText":
				var text string
				if err := dec.DecodeElement(&text, &t); err == nil {
					b.WriteString(text)
				}
			case "tab":
				b.WriteByte('\t')
			case "br", "cr":
				b.WriteByte('\n')
			case "p":
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
			}
		}
	}
	return spaceCollapse.ReplaceAllString(b.String(), " ")
}

func normalizeText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, line := range lines {
		line = strings.TrimRight(line, " \t")
		if strings.TrimSpace(line) == "" {
			blank++
			if blank <= 2 {
				out = append(out, "")
			}
			continue
		}
		blank = 0
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
