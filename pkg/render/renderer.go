package render

import (
	"bytes"
	"html/template"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"

	"github.com/nuTechnologies/opencloud_httpd/pkg/render/tags"
)

// TreeProvider is an alias for tags.TreeProvider for external use
type TreeProvider = tags.TreeProvider

// DirectoryLister is an alias for tags.DirectoryLister for external use
type DirectoryLister = tags.DirectoryLister

// RenderedPage holds the result of rendering a markdown page
type RenderedPage struct {
	Frontmatter *Frontmatter
	HTML        template.HTML
	Title       string // From frontmatter or first H1
}

// Renderer converts markdown to HTML with custom tag support
type Renderer struct {
	md        goldmark.Markdown
	tagParser *tags.Parser
}

// NewRenderer creates a new markdown renderer
func NewRenderer() *Renderer {
	md := goldmark.New(
		goldmark.WithExtensions(
			extension.GFM, // GitHub Flavored Markdown: tables, strikethrough, autolinks, task lists
			extension.Footnote,
			extension.Typographer,
		),
		goldmark.WithParserOptions(
			parser.WithAutoHeadingID(), // Auto-generate heading IDs for anchors
		),
		goldmark.WithRendererOptions(
			html.WithUnsafe(), // Allow raw HTML (needed for custom tags)
		),
	)

	return &Renderer{
		md:        md,
		tagParser: tags.NewParser(),
	}
}

// RenderMarkdown converts a markdown string to HTML (without frontmatter/tags)
func (r *Renderer) RenderMarkdown(md string) (string, error) {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(md), &buf); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// Render converts markdown content to HTML
func (r *Renderer) Render(content []byte, currentPath string) (*RenderedPage, error) {
	return r.RenderWithContext(content, currentPath, nil, nil)
}

// RenderWithTree converts markdown content to HTML with tree context for dynamic tags
func (r *Renderer) RenderWithTree(content []byte, currentPath string, tree tags.TreeProvider) (*RenderedPage, error) {
	return r.RenderWithContext(content, currentPath, tree, nil)
}

// RenderWithContext converts markdown content to HTML with full context
func (r *Renderer) RenderWithContext(content []byte, currentPath string, tree tags.TreeProvider, dirLister tags.DirectoryLister) (*RenderedPage, error) {
	// Parse frontmatter
	fm, mdContent, err := ParseFrontmatter(content)
	if err != nil {
		return nil, err
	}

	// Process custom tags before markdown rendering
	ctx := &tags.RenderContext{
		CurrentPath: currentPath,
		Tree:        tree,
		DirLister:   dirLister,
	}
	processed := r.tagParser.ProcessWithContext(mdContent, ctx)

	// Render markdown to HTML
	var buf bytes.Buffer
	if err := r.md.Convert(processed, &buf); err != nil {
		return nil, err
	}

	// Determine title
	title := fm.Title
	if title == "" {
		title = extractFirstHeading(buf.Bytes())
	}

	return &RenderedPage{
		Frontmatter: fm,
		HTML:        template.HTML(buf.String()),
		Title:       title,
	}, nil
}

// extractFirstHeading tries to find the first H1 in rendered HTML
func extractFirstHeading(html []byte) string {
	// Simple extraction - find first <h1>...</h1>
	start := bytes.Index(html, []byte("<h1"))
	if start == -1 {
		return ""
	}

	// Find the closing >
	tagEnd := bytes.Index(html[start:], []byte(">"))
	if tagEnd == -1 {
		return ""
	}

	contentStart := start + tagEnd + 1
	end := bytes.Index(html[contentStart:], []byte("</h1>"))
	if end == -1 {
		return ""
	}

	// Strip any inner HTML tags (like anchor links)
	title := html[contentStart : contentStart+end]
	title = stripHTMLTags(title)

	return string(bytes.TrimSpace(title))
}

// stripHTMLTags removes HTML tags from content
func stripHTMLTags(content []byte) []byte {
	var result []byte
	inTag := false

	for _, b := range content {
		if b == '<' {
			inTag = true
		} else if b == '>' {
			inTag = false
		} else if !inTag {
			result = append(result, b)
		}
	}

	return result
}
