package rag

import "testing"

func TestClassifyIntent(t *testing.T) {
	tests := []struct {
		name     string
		question string
		article  string
		want     string
	}{
		{name: "article lookup", question: "安全生产法第二十一条说什么", article: "第二十一条", want: IntentArticleLookup},
		{name: "penalty lookup", question: "未设置安全管理机构会怎么处罚", want: IntentPenaltyLookup},
		{name: "responsibility lookup", question: "主要负责人有哪些安全生产职责", want: IntentResponsibilityLookup},
		{name: "compliance judgement", question: "这种做法是否合规", want: IntentComplianceJudgement},
		{name: "procedure checklist", question: "隐患排查应该怎么做", want: IntentProcedureChecklist},
		{name: "comparison", question: "安全生产法和消防法的区别", want: IntentComparison},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, _ := classifyIntent(tt.question, tt.article)
			if got != tt.want {
				t.Fatalf("classifyIntent() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLooksLikeFollowup(t *testing.T) {
	if !looksLikeFollowup("那这个要怎么做") {
		t.Fatal("expected short pronoun question to be treated as a follow-up")
	}
	if looksLikeFollowup("主要负责人有哪些安全生产职责，请按法律依据说明") {
		t.Fatal("expected standalone question not to be treated as a follow-up")
	}
}
