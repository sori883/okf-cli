package okf_test

import "github.com/sori883/okf-cli/internal/okf"

// CurrentKnowledge は層 B2(okfconformance.CurrentKnowledgeFilter)。
func (adapter) CurrentKnowledge(root string) ([]string, error) {
	b, err := okf.Read(root)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range b.List(okf.Query{Current: true}) {
		ids = append(ids, r.Concept.ID)
	}
	return ids, nil
}
