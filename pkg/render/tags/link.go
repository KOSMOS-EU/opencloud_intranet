package tags

import (
	"path"
	"strings"
)

// LinkTag renders internal links
// Syntax: [[link:/path/to/page label="Custom Label"]]
type LinkTag struct{}

func (t *LinkTag) Name() string { return "link" }

func (t *LinkTag) Render(arg string, attrs map[string]string, currentPath string) string {
	if arg == "" {
		return "<!-- link: missing path -->"
	}

	href := arg
	if !strings.HasPrefix(href, "/") && !strings.HasPrefix(href, "http") {
		// Relative path - make absolute based on current page
		href = path.Join(path.Dir(currentPath), arg)
	}

	label := attrs["label"]
	if label == "" {
		// Use path as label
		label = path.Base(strings.TrimSuffix(href, "/"))
	}

	return `<a href="` + escapeHTML(href) + `" class="internal-link">` + escapeHTML(label) + `</a>`
}
