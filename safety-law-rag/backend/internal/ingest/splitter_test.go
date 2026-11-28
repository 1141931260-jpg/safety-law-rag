package ingest

import (
	"strings"
	"testing"
)

func TestExtractMetadata(t *testing.T) {
	meta := ExtractMetadata("GB 30871-2022 危险化学品企业特殊作业安全规范.md", "本标准自2022年10月1日起实施。")
	if meta.DocCode != "GB 30871-2022" {
		t.Fatalf("DocCode = %q, want GB 30871-2022", meta.DocCode)
	}
	if meta.EffectiveDate != "2022-10-01" {
		t.Fatalf("EffectiveDate = %q, want 2022-10-01", meta.EffectiveDate)
	}
	if meta.LawStatus != LawStatusActive {
		t.Fatalf("LawStatus = %q, want active", meta.LawStatus)
	}

	old := ExtractMetadata("GB 30871-2014（已废止）.md", "旧版标准")
	if old.LawStatus != LawStatusAbolished {
		t.Fatalf("old.LawStatus = %q, want abolished", old.LawStatus)
	}
}

func TestSplitStatutePreservesPreambleAndCleanContent(t *testing.T) {
	text := `中华人民共和国安全生产法（2021年修正）
自2021年9月1日起施行。

第一章 总则
第一条 为了加强安全生产工作，防止和减少生产安全事故，制定本法。
第二条 在中华人民共和国领域内从事生产经营活动的单位的安全生产，适用本法。

第二章 生产经营单位的安全生产保障
第二十一条 生产经营单位的主要负责人对本单位安全生产工作负有下列职责。`

	chunks := SplitTextWithContext("中华人民共和国安全生产法.md", "安全生产法", text, 1000, 150)
	if len(chunks) != 4 {
		t.Fatalf("len(chunks) = %d, want 4 (preamble + 3 articles)", len(chunks))
	}
	if chunks[0].ClauseID != "前言" {
		t.Fatalf("chunks[0].ClauseID = %q, want 前言", chunks[0].ClauseID)
	}
	if chunks[3].ClauseID != "第二十一条" {
		t.Fatalf("chunks[3].ClauseID = %q, want 第二十一条", chunks[3].ClauseID)
	}
	if !strings.Contains(chunks[3].Breadcrumb, "第二章") || !strings.Contains(chunks[3].Breadcrumb, "第二十一条") {
		t.Fatalf("unexpected breadcrumb: %q", chunks[3].Breadcrumb)
	}
	// Content itself must remain pure without injected breadcrumb prefix.
	if strings.HasPrefix(chunks[3].Content, "[") {
		t.Fatalf("chunks[3].Content should not be polluted with breadcrumb: %q", chunks[3].Content)
	}
}

func TestSplitGBStandardHierarchy(t *testing.T) {
	text := `前言
本文件于2022.10.1正式生效。

5 动火作业
5.1 作业分级
5.1.1 固定动火区外的动火作业分为特级动火、一级动火和二级动火三个级别。
5.2 作业基本要求
5.2.1 动火作业前应清除动火现场及周围的易燃物品。
5.3 动火分析及合格标准
5.3.1 动火分析与动火作业间隔一般不超过30分钟。`

	chunks := SplitTextWithContext("GB 30871-2022.md", "GB 30871-2022", text, 1000, 150)
	if len(chunks) < 4 {
		t.Fatalf("expected >=4 chunks, got %d", len(chunks))
	}
	var found531 *Chunk
	for i := range chunks {
		if chunks[i].ClauseID == "5.3.1" {
			found531 = &chunks[i]
			break
		}
	}
	if found531 == nil {
		t.Fatalf("expected clause 5.3.1 in chunks: %+v", chunks)
	}
	if !strings.Contains(found531.Breadcrumb, "GB 30871-2022") || !strings.Contains(found531.Breadcrumb, "5 动火作业") || !strings.Contains(found531.Breadcrumb, "5.3.1") {
		t.Fatalf("unexpected GB breadcrumb: %q", found531.Breadcrumb)
	}
	// Ensure date "2022.10.1" did not create a bogus clause.
	for _, ch := range chunks {
		if ch.ClauseID == "2022.10.1" {
			t.Fatalf("date was misclassified as GB clause: %+v", ch)
		}
	}
}
