package db

type Document struct {
	ID            string `json:"id"`
	Title         string `json:"title"`
	FilePath      string `json:"file_path,omitempty"`
	FileType      string `json:"file_type"`
	Status        string `json:"status"`
	DocCode       string `json:"doc_code"`
	EffectiveDate string `json:"effective_date"`
	LawStatus     string `json:"law_status"`
	CreatedAt     string `json:"created_at"`
}

type Chunk struct {
	ID            string `json:"id"`
	DocumentID    string `json:"document_id"`
	Content       string `json:"content"`
	Page          int    `json:"page"`
	ChunkIndex    int    `json:"chunk_index"`
	ClauseID      string `json:"clause_id,omitempty"`
	Breadcrumb    string `json:"breadcrumb,omitempty"`
	Metadata      string `json:"metadata"`
	Title         string `json:"title,omitempty"`
	DocCode       string `json:"doc_code,omitempty"`
	EffectiveDate string `json:"effective_date,omitempty"`
	LawStatus     string `json:"law_status,omitempty"`
}
