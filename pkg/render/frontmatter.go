package render

import (
	"bytes"
	"time"

	"gopkg.in/yaml.v3"
)

// Frontmatter holds parsed YAML frontmatter from markdown files
type Frontmatter struct {
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	Tags        []string `yaml:"tags"`
	Author      string   `yaml:"author"`
	Date        string   `yaml:"date"`
	ParsedDate  time.Time
}

var frontmatterDelimiter = []byte("---")

// ParseFrontmatter extracts YAML frontmatter from markdown content
// Returns the frontmatter, remaining content, and any error
func ParseFrontmatter(content []byte) (*Frontmatter, []byte, error) {
	content = bytes.TrimSpace(content)

	// Check if content starts with ---
	if !bytes.HasPrefix(content, frontmatterDelimiter) {
		return &Frontmatter{}, content, nil
	}

	// Find the closing ---
	rest := content[3:]
	idx := bytes.Index(rest, frontmatterDelimiter)
	if idx == -1 {
		return &Frontmatter{}, content, nil
	}

	// Extract frontmatter YAML
	fmData := bytes.TrimSpace(rest[:idx])
	remaining := bytes.TrimSpace(rest[idx+3:])

	var fm Frontmatter
	if err := yaml.Unmarshal(fmData, &fm); err != nil {
		// Return content as-is if YAML parsing fails
		return &Frontmatter{}, content, nil
	}

	// Parse date if present
	if fm.Date != "" {
		// Try common date formats
		formats := []string{
			"2006-01-02",
			"2006-01-02T15:04:05Z",
			"2006-01-02 15:04:05",
			time.RFC3339,
		}
		for _, format := range formats {
			if t, err := time.Parse(format, fm.Date); err == nil {
				fm.ParsedDate = t
				break
			}
		}
	}

	return &fm, remaining, nil
}
