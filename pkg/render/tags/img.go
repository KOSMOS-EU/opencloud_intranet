package tags

import (
	"fmt"
	"strings"
)

// ImgTag renders images via the media proxy with optional transformation
// Syntax: [[img:/path/to/image.png w=400 h=300 fit=cover caption="Text" align=right]]
type ImgTag struct{}

func (t *ImgTag) Name() string { return "img" }

func (t *ImgTag) Render(arg string, attrs map[string]string, currentPath string) string {
	if arg == "" {
		return "<!-- img: missing path -->"
	}

	// Build proxy URL with transform params
	path := strings.TrimPrefix(arg, "/")
	url := "/_media/" + path

	// Add query parameters for transformations
	var params []string
	if w := attrs["w"]; w != "" {
		params = append(params, "w="+w)
	}
	if h := attrs["h"]; h != "" {
		params = append(params, "h="+h)
	}
	if fit := attrs["fit"]; fit != "" {
		params = append(params, "fit="+fit)
	}

	if len(params) > 0 {
		url += "?" + strings.Join(params, "&")
	}

	// Build HTML
	caption := attrs["caption"]
	align := attrs["align"]
	alt := attrs["alt"]
	if alt == "" {
		alt = caption
	}

	classes := []string{"img-container"}
	if align != "" {
		classes = append(classes, "align-"+align)
	}

	var html strings.Builder
	html.WriteString(fmt.Sprintf(`<figure class="%s">`, strings.Join(classes, " ")))
	html.WriteString(fmt.Sprintf(`<img src="%s" alt="%s" loading="lazy">`, url, escapeHTML(alt)))
	if caption != "" {
		html.WriteString(fmt.Sprintf(`<figcaption>%s</figcaption>`, escapeHTML(caption)))
	}
	html.WriteString(`</figure>`)

	return html.String()
}

func escapeHTML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	return s
}
