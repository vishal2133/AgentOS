package main

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"path"
	"strings"
)

// Only inert text enters the API. The original file is never written to disk.
type attachment struct {
	Name  string   `json:"name"`
	Pages []string `json:"pages"`
}

func validAttachments(files []attachment) bool {
	if len(files) > 3 {
		return false
	}
	seen := map[string]bool{}
	size := 0
	for _, file := range files {
		name := strings.ToLower(file.Name)
		ext := path.Ext(name)
		if len(name) > 180 || strings.TrimSpace(name) == "" || seen[name] || strings.ContainsAny(name, "/\\\x00\r\n") || len(file.Pages) < 1 || len(file.Pages) > 200 {
			return false
		}
		seen[name] = true
		switch ext {
		case ".pdf":
		case ".docx", ".txt", ".md", ".markdown", ".csv", ".json", ".yaml", ".yml", ".toml", ".xml", ".html", ".css", ".scss", ".sql", ".py", ".js", ".jsx", ".ts", ".tsx", ".java", ".c", ".cpp", ".h", ".hpp", ".cs", ".go", ".rs", ".rb", ".php", ".kt", ".swift", ".sh", ".ps1", ".log", ".rst":
			if len(file.Pages) != 1 {
				return false
			}
		default:
			return false
		}
		content := false
		for _, text := range file.Pages {
			size += len(text)
			if size > 300000 || strings.ContainsRune(text, 0) {
				return false
			}
			if strings.TrimSpace(text) != "" {
				content = true
			}
		}
		if !content {
			return false
		}
	}
	return true
}

// A follow-up references the original upload instead of storing another copy.
// Resolve only within the same thread, owner and agent, never from a public run.
func hydrateDocuments(ctx context.Context, tx pgx.Tx, id pgtype.UUID, raw []byte) ([]byte, error) {
	var data struct {
		Chat    bool                       `json:"chat"`
		Context map[string]json.RawMessage `json:"context"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if !data.Chat || data.Context["source"] == nil {
		return raw, nil
	}
	var input []byte
	err := tx.QueryRow(ctx, `SELECT jsonb_set(r.input,'{context,documents}',s.input->'context'->'documents')
 FROM agent_runs r JOIN chat_turns t ON t.run_id=r.id
 JOIN agent_runs s ON s.id=(r.input->'context'->>'source')::uuid AND r.user_id=s.user_id AND r.agent_id=s.agent_id
 JOIN chat_turns st ON st.run_id=s.id AND st.thread_id=t.thread_id
 WHERE r.id=$1 AND s.input->'context' ? 'documents'`, id).Scan(&input)
	return input, err
}
