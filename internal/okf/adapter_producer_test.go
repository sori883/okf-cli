package okf_test

import "github.com/sori883/okf-cli/internal/okf"

// SetFrontmatterField、CreateConcept、RegenerateIndex は層 D(okfconformance.Producer)。

func (adapter) SetFrontmatterField(src []byte, key, value string) ([]byte, error) {
	return okf.SetField(src, key, value)
}

func (adapter) CreateConcept(root, id, typ string) error {
	_, err := okf.CreateConcept(root, id, okf.NewConcept{Type: typ})
	return err
}

func (adapter) RegenerateIndex(root string) error {
	_, err := okf.WriteIndexes(root)
	return err
}
