package rag

import (
	"fmt"
	"strings"

	"safety-law-rag/backend/internal/db"
)

func BuildPrompt(question string, chunks []db.Chunk) string {
	var b strings.Builder
	for i, c := range chunks {
		fmt.Fprintf(&b, "[来源 %d]\n文件：%s\n页码：%d\n片段编号：%d\n内容：%s\n\n", i+1, c.Title, c.Page, c.ChunkIndex, c.Content)
	}
	return fmt.Sprintf(`你是安全法律法规问答助手。

你只能根据下面提供的资料回答问题。
如果资料中没有明确依据，请回答：“知识库中未找到明确依据。”
不要编造法律条文、条款编号、日期、处罚金额或来源。
回答时必须给出引用来源。

资料：
%s

用户问题：
%s

回答要求：
1. 先给出直接结论
2. 再列出依据
3. 每条依据必须标注来源
4. 如果资料不足，明确说明资料不足`, b.String(), question)
}
