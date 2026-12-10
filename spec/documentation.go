package spec

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed documentation/overview.md documentation/language.md documentation/lifecycle.md documentation/market_data.md
//go:embed documentation/research_guidelines.md
//go:embed documentation/data_availability.md
//go:embed documentation/trading.md documentation/option_chain.md documentation/results.md documentation/examples.md
var documentation embed.FS

var documentationFiles = map[string]string{
	"overview":            "documentation/overview.md",
	"research_guidelines": "documentation/research_guidelines.md",
	"language":            "documentation/language.md",
	"lifecycle":           "documentation/lifecycle.md",
	"market_data":         "documentation/market_data.md",
	"data_availability":   "documentation/data_availability.md",
	"trading":             "documentation/trading.md",
	"option_chain":        "documentation/option_chain.md",
	"results":             "documentation/results.md",
	"examples":            "documentation/examples.md",
}

// DocumentationTopics lists the chapters available to MCP clients.
func DocumentationTopics() []string {
	topics := make([]string, 0, len(documentationFiles))
	for topic := range documentationFiles {
		topics = append(topics, topic)
	}
	sort.Strings(topics)
	return topics
}

// GetDocumentation reads one embedded chapter without accessing the filesystem.
func GetDocumentation(topic string) (string, error) {
	if topic == "" {
		topic = "overview"
	}
	path, ok := documentationFiles[topic]
	if !ok {
		return "", fmt.Errorf("unknown documentation topic %q; valid topics: %s", topic, strings.Join(DocumentationTopics(), ", "))
	}
	content, err := documentation.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read documentation topic %q: %w", topic, err)
	}
	return string(content), nil
}
