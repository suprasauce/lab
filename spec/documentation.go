package spec

import (
	"embed"
	"fmt"
	"sort"
	"strings"
)

//go:embed documentation
var documentation embed.FS

var documentationFiles = map[string]string{
	"overview":            "documentation/overview.md",
	"scripting":           "documentation/scripting.md",
	"starlark":            "documentation/starlark.md",
	"context":             "documentation/apis/context.md",
	"simulation":          "documentation/apis/simulation.md",
	"chart":               "documentation/apis/chart.md",
	"date":                "documentation/apis/date.md",
	"trading":             "documentation/apis/trading.md",
	"option_chain":        "documentation/apis/option_chain.md",
	"research_guidelines": "documentation/research_guidelines.md",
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
