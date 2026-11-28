package ingest

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	LawStatusActive    = "active"
	LawStatusAbolished = "abolished"
	LawStatusFuture    = "future"
	LawStatusUnknown   = "unknown"
)

type LawMetadata struct {
	DocCode       string
	EffectiveDate string
	LawStatus     string
}

var (
	reStandardCode = regexp.MustCompile(`(?i)\b((?:GB|AQ|HG|SY|JB|JT|JGJ|DL|SH|XF|WS|HJ)(?:/[TZ])?\s*\d{3,5}(?:\.\d+)?[-—]\d{4})\b`)
	reOrderCode    = regexp.MustCompile(`(?:应急管理部|国务院|主席|国家安全生产监督管理总局)令第[一二三四五六七八九十百千万零〇\d]+号`)
	reEffectiveCN  = regexp.MustCompile(`(?:自|于)?(\d{4})年(\d{1,2})月(\d{1,2})日(?:起)?(?:施行|实施|生效)`)
	reEffectiveISO = regexp.MustCompile(`(?:实施日期|施行日期|生效日期)[:：\s]*(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})`)
)

func NormalizeLawStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case LawStatusActive:
		return LawStatusActive
	case LawStatusAbolished:
		return LawStatusAbolished
	case LawStatusFuture:
		return LawStatusFuture
	case LawStatusUnknown:
		return LawStatusUnknown
	default:
		return LawStatusActive
	}
}

func IsValidLawStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case LawStatusActive, LawStatusAbolished, LawStatusFuture, LawStatusUnknown:
		return true
	default:
		return false
	}
}

func ExtractMetadata(title, content string) LawMetadata {
	sample := title + "\n" + firstRunes(content, 1500)
	meta := LawMetadata{
		LawStatus: LawStatusActive,
	}

	if m := reStandardCode.FindStringSubmatch(sample); len(m) > 1 {
		code := strings.ToUpper(strings.TrimSpace(m[1]))
		code = strings.ReplaceAll(code, "—", "-")
		code = regexp.MustCompile(`\s+`).ReplaceAllString(code, " ")
		meta.DocCode = code
	} else if m := reOrderCode.FindString(sample); m != "" {
		meta.DocCode = strings.TrimSpace(m)
	}

	if m := reEffectiveCN.FindStringSubmatch(sample); len(m) == 4 {
		meta.EffectiveDate = formatDate(m[1], m[2], m[3])
	} else if m := reEffectiveISO.FindStringSubmatch(sample); len(m) == 4 {
		meta.EffectiveDate = formatDate(m[1], m[2], m[3])
	}

	if strings.Contains(title, "废止") || strings.Contains(title, "失效") {
		meta.LawStatus = LawStatusAbolished
	}
	return meta
}

func formatDate(y, m, d string) string {
	yi, err1 := strconv.Atoi(y)
	mi, err2 := strconv.Atoi(m)
	di, err3 := strconv.Atoi(d)
	if err1 != nil || err2 != nil || err3 != nil || mi < 1 || mi > 12 || di < 1 || di > 31 {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", yi, mi, di)
}

func firstRunes(text string, n int) string {
	rs := []rune(text)
	if len(rs) <= n {
		return text
	}
	return string(rs[:n])
}
