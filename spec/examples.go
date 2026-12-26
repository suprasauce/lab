package spec

import (
	"embed"
	"fmt"
	"strings"
)

//go:embed examples/*.star
var examples embed.FS

// ExampleIDs returns the embedded strategy names in filename order.
func ExampleIDs() ([]string, error) {
	entries, err := examples.ReadDir("examples")
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".star"); ok && !entry.IsDir() {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func ExampleScript(id string) (string, error) {
	if strings.ContainsAny(id, "/\\") {
		return "", fmt.Errorf("invalid example ID %q", id)
	}
	source, err := examples.ReadFile("examples/" + id + ".star")
	if err != nil {
		return "", fmt.Errorf("unknown example ID %q; call get_examples without an ID to list strategies", id)
	}
	return string(source), nil
}
