package db

type Document struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	FilePath  string `json:"file_path,omitempty"`
	FileType  string `json:"file_type"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

type Chunk struct {
	ID          string `json:"id"`
	DocumentID  string `json:"document_id"`
	Content     string `json:"content"`
	Page        int    `json:"page"`
	ChunkIndex  int    `json:"chunk_index"`
	Metadata    string `json:"metadata"`
	Title       string `json:"title,omitempty"`
}
