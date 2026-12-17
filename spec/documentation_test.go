package spec

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/itchyny/gojq"
)

func TestGuideIndexAndLinks(t *testing.T) {
	index, err := GetDocumentation("overview")
	if err != nil {
		t.Fatal(err)
	}
	links := regexp.MustCompile(`\[[^\]\n]+\]\(([^)]+)\)`)
	checkLinks := func(file, text string) {
		for _, link := range links.FindAllStringSubmatch(text, -1) {
			target, _, _ := strings.Cut(link[1], "#")
			if target == "" || strings.Contains(target, "://") {
				continue
			}
			if _, err := os.Stat(path.Join(path.Dir(file), target)); err != nil {
				t.Errorf("%s: broken link %s: %v", file, target, err)
			}
		}
	}
	mcp, err := os.ReadFile("mcp.md")
	if err != nil {
		t.Fatal(err)
	}
	checkLinks("mcp.md", string(mcp))
	err = fs.WalkDir(documentation, "documentation", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		topic := strings.TrimSuffix(entry.Name(), ".md")
		if documentationFiles[topic] != file {
			t.Errorf("%s should be registered as %q", file, topic)
		}
		link := "[" + topic + "](" + strings.TrimPrefix(file, "documentation/") + ")"
		if !strings.Contains(index, link) {
			t.Errorf("overview is missing %s", link)
		}
		content, err := GetDocumentation(topic)
		if err != nil {
			return err
		}
		checkLinks(file, content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestResultsExampleQuery(t *testing.T) {
	doc, err := GetDocumentation("results")
	if err != nil {
		t.Fatal(err)
	}
	block := func(language string) string {
		_, rest, _ := strings.Cut(doc, "```"+language)
		code, _, _ := strings.Cut(rest, "```")
		return code
	}
	var input any
	if err := json.Unmarshal([]byte(block("json")), &input); err != nil {
		t.Fatal(err)
	}
	query, err := gojq.Parse(block("jq"))
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run(input)
	row, ok := iter.Next()
	if !ok {
		t.Fatal("documented query returned no output")
	}
	if err, ok := row.(error); ok {
		t.Fatal(err)
	}
	data, err := json.Marshal(row)
	if err != nil || string(data) != `{"final_pnl":20,"id":"1","trades":2}` {
		t.Fatalf("unexpected result %s, error %v", data, err)
	}
}
