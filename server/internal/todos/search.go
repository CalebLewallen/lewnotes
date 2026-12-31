package todos

import (
	"context"
	"fmt"

	"github.com/caleblewallen/lewnotes/server/internal/index"
)

// SearchFilter is a parsed todo search ready for the index.
type SearchFilter struct {
	Text        string // FTS5 MATCH expression; empty means filter-only
	Statuses    []string
	NegStatuses []string
	Projects    []string
	NegProjects []string
	Contexts    []string
	NegContexts []string
	PathPrefix  string
	Limit       int
	Offset      int
}

// SearchHit is one todo line returned by GET /search.
type SearchHit struct {
	Item
	Snippet string `json:"snippet"`
}

// SearchResult is one page of todo search hits.
type SearchResult struct {
	Hits  []SearchHit `json:"hits"`
	Total int         `json:"total"`
}

// Search returns indexed todo lines matching a parsed query.
func (s *Service) Search(ctx context.Context, filter SearchFilter) (SearchResult, error) {
	if s.index == nil {
		return SearchResult{}, fmt.Errorf("search todos: index unavailable")
	}
	rows, total, err := s.index.SearchTodos(ctx, index.TodoSearchFilter{
		Match:       filter.Text,
		Statuses:    filter.Statuses,
		NegStatuses: filter.NegStatuses,
		Projects:    filter.Projects,
		NegProjects: filter.NegProjects,
		Contexts:    filter.Contexts,
		NegContexts: filter.NegContexts,
		PathPrefix:  filter.PathPrefix,
		Today:       s.now().UTC().Format("2006-01-02"),
		Limit:       filter.Limit,
		Offset:      filter.Offset,
	})
	if err != nil {
		return SearchResult{}, err
	}
	result := SearchResult{Hits: make([]SearchHit, 0, len(rows)), Total: total}
	resolver := s.newResolver(ctx)
	for _, row := range rows {
		item := Item{
			Path:     row.FilePath,
			Line:     row.Line,
			LineHash: row.LineHash,
			Raw:      row.Raw,
			Fields: Fields{
				Completed:      row.Completed,
				Priority:       row.Priority,
				CreationDate:   row.CreationDate,
				CompletionDate: row.CompletionDate,
				Description:    row.Description,
				Projects:       append([]string{}, row.Projects...),
				Contexts:       append([]string{}, row.Contexts...),
				Due:            row.DueDate,
				Metadata:       cloneMetadata(row.Metadata),
			},
		}
		resolver.attach(ctx, &item)
		result.Hits = append(result.Hits, SearchHit{Item: item, Snippet: row.Snippet})
	}
	return result, nil
}
