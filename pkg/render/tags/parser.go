package tags

import (
	"regexp"
	"strings"
)

// Tag represents a custom tag that can be rendered
type Tag interface {
	// Name returns the tag name (e.g., "img", "toc", "info")
	Name() string
	// Render returns the HTML replacement for this tag
	Render(arg string, attrs map[string]string, currentPath string) string
}

// ContextTag is a tag that needs access to the navigation tree
type ContextTag interface {
	Tag
	// RenderWithContext renders with full context (tree access)
	RenderWithContext(arg string, attrs map[string]string, ctx *RenderContext) string
}

// Parser processes custom [[tag]] syntax in markdown
type Parser struct {
	tags map[string]Tag
}

// NewParser creates a new tag parser with all registered tags
func NewParser() *Parser {
	p := &Parser{
		tags: make(map[string]Tag),
	}

	// Register all tags
	p.Register(&TocTag{})
	p.Register(&ImgTag{})
	p.Register(&LinkTag{})
	p.Register(&BadgeTag{})
	p.Register(&InfoTag{})
	p.Register(&WarningTag{})
	p.Register(&TipTag{})
	p.Register(&DangerTag{})

	// Context-aware tags
	p.Register(&DirectoryTag{})
	p.Register(&ChildrenTag{})
	p.Register(&TaggedTag{})

	return p
}

// Register adds a tag handler
func (p *Parser) Register(tag Tag) {
	p.tags[tag.Name()] = tag
}

// Tag pattern: [[name]] or [[name:arg]] or [[name:arg key="value"]] or [[name key="value"]]
var tagPattern = regexp.MustCompile(`\[\[(\w+)(?::([^\s\]]+))?([^\]]*)\]\]`)

// Attribute pattern: key="value" or key='value'
var attrPattern = regexp.MustCompile(`(\w+)=["']([^"']+)["']`)

// Process replaces all [[tag]] occurrences with rendered HTML
func (p *Parser) Process(content []byte, currentPath string) []byte {
	return p.ProcessWithContext(content, &RenderContext{CurrentPath: currentPath})
}

// ProcessWithContext replaces all [[tag]] occurrences with rendered HTML using full context
func (p *Parser) ProcessWithContext(content []byte, ctx *RenderContext) []byte {
	result := tagPattern.ReplaceAllFunc(content, func(match []byte) []byte {
		groups := tagPattern.FindSubmatch(match)
		if len(groups) < 2 {
			return match
		}

		tagName := string(groups[1])
		arg := ""
		if len(groups) > 2 {
			arg = string(groups[2])
		}

		attrStr := ""
		if len(groups) > 3 {
			attrStr = string(groups[3])
		}

		// Parse attributes
		attrs := parseAttributes(attrStr)

		// Find tag handler
		tag, ok := p.tags[tagName]
		if !ok {
			// Unknown tag, leave as-is
			return match
		}

		// Check if tag supports context
		if ctxTag, ok := tag.(ContextTag); ok && ctx != nil && (ctx.Tree != nil || ctx.DirLister != nil) {
			html := ctxTag.RenderWithContext(arg, attrs, ctx)
			return []byte(html)
		}

		// Fall back to simple render
		currentPath := ""
		if ctx != nil {
			currentPath = ctx.CurrentPath
		}
		html := tag.Render(arg, attrs, currentPath)
		return []byte(html)
	})

	return result
}

// parseAttributes extracts key="value" pairs from a string
func parseAttributes(s string) map[string]string {
	attrs := make(map[string]string)

	matches := attrPattern.FindAllStringSubmatch(s, -1)
	for _, m := range matches {
		if len(m) >= 3 {
			attrs[m[1]] = m[2]
		}
	}

	// Also handle bare words (e.g., [[warning Some text here]])
	// Remove all key="value" pairs and treat remainder as implicit "text"
	remaining := attrPattern.ReplaceAllString(s, "")
	remaining = strings.TrimSpace(remaining)
	if remaining != "" && attrs["text"] == "" {
		attrs["text"] = remaining
	}

	return attrs
}
