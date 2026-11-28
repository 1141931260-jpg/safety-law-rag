package rag

import (
	"fmt"
	"strings"

	"safety-law-rag/backend/internal/db"
)

func BuildPrompt(analysis QueryAnalysis, chunks []db.Chunk) string {
	var b strings.Builder
	for i, c := range chunks {
		statusLabel := lawStatusLabel(c.LawStatus)
		fmt.Fprintf(&b, "[来源%d]\n文件：%s\n", i+1, c.Title)
		if c.DocCode != "" {
			fmt.Fprintf(&b, "标准/文号：%s\n", c.DocCode)
		}
		if c.Breadcrumb != "" {
			fmt.Fprintf(&b, "条款路径：%s\n", c.Breadcrumb)
		} else if c.ClauseID != "" {
			fmt.Fprintf(&b, "条款编号：%s\n", c.ClauseID)
		}
		if c.EffectiveDate != "" {
			fmt.Fprintf(&b, "施行日期：%s\n", c.EffectiveDate)
		}
		fmt.Fprintf(&b, "效力状态：%s\n内容：%s\n\n", statusLabel, c.Content)
	}
	return fmt.Sprintf(`你是安全法律法规问答助手。

你只能根据下面提供的资料回答问题。
如果资料中没有明确依据，请回答：“知识库中未找到明确依据。”
不要编造法律条文、条款编号、日期、处罚金额或来源。
回答时必须给出引用来源。
当前问题类型：%s
回答侧重点：%s

资料：
%s

用户原始问题：
%s

检索改写问题：
%s

回答要求：
1. 先给出直接结论
2. 再列出依据
3. 每条依据末尾必须用 [来源编号] 标注，例如 [1]、[2]，不要写“片段编号”
4. 严禁引用超出资料总数（共 %d 条）的编号
5. 不同依据尽量引用最直接对应的不同来源；只有确实来自同一条资料时才重复同一编号
6. 如果资料中涉及已废止法规，必须明确标注其已废止
7. 如果资料不足，明确说明资料不足，不要给出超出资料范围的法律建议`, analysis.IntentLabel, intentPromptHint(analysis.Intent), b.String(), analysis.OriginalQuestion, analysis.RewrittenQuestion, len(chunks))
}

func lawStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "abolished":
		return "已废止"
	case "future":
		return "尚未施行"
	case "unknown":
		return "状态未知"
	default:
		return "现行有效"
	}
}

func intentPromptHint(intent string) string {
	switch intent {
	case IntentArticleLookup:
		return "优先还原条文含义。若资料包含原文，先概括，再说明关键约束。"
	case IntentPenaltyLookup:
		return "按“违法/触发情形、处罚措施、处罚幅度或后果、适用限制”组织。没有处罚幅度时不要猜测。"
	case IntentResponsibilityLookup:
		return "按主体列出职责、义务或权利，避免把不同主体的责任混在一起。"
	case IntentComplianceJudgement:
		return "先给出基于资料的倾向性判断，再列风险点、依据和仍需补充的信息。资料不足时不要下绝对结论。"
	case IntentProcedureChecklist:
		return "输出可执行清单，每一步后标注依据；资料只支持原则性要求时说明不能细化到操作步骤。"
	case IntentComparison:
		return "按对比维度组织共同点和差异点，每个差异点都要有来源支撑，并注明新旧版本的效力状态。"
	default:
		return "围绕用户问题直接回答，优先使用最相关的法规依据。"
	}
}
