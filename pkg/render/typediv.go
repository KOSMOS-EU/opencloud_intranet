package render

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/nuTechnologies/opencloud_httpd/pkg/webdav"
)

// DivParams defines layout parameters from _type_div file content
type DivParams struct {
	Display   string `json:"display"`   // flex or grid
	Direction string `json:"direction"` // row or column (flex only)
	Wrap      string `json:"wrap"`      // wrap or nowrap
	Gap       string `json:"gap"`       // CSS gap value
	Columns   int    `json:"columns"`   // grid columns
	Align     string `json:"align"`     // align-items
	Padding   string `json:"padding"`   // CSS padding
}

// ContainerRenderer renders _type_div containers recursively
type ContainerRenderer struct {
	client     *webdav.Client
	publicLink string
	renderer   *Renderer
}

// NewContainerRenderer creates a container renderer
func NewContainerRenderer(client *webdav.Client, publicLink string, renderer *Renderer) *ContainerRenderer {
	return &ContainerRenderer{
		client:     client,
		publicLink: publicLink,
		renderer:   renderer,
	}
}

// RenderContainer renders a directory as a div container with its children
func (cr *ContainerRenderer) RenderContainer(ctx context.Context, dirPath string, depth int) (string, error) {
	if depth > 10 {
		return "<!-- max depth reached -->", nil
	}

	// List directory contents
	files, err := cr.client.ListDir(ctx, cr.publicLink, dirPath)
	if err != nil {
		return "", fmt.Errorf("list %s: %w", dirPath, err)
	}

	// Find _type_div and read params
	var params DivParams
	isDiv := false
	for _, f := range files {
		if f.Name == "_type_div" {
			isDiv = true
			content, _, _, err := cr.client.GetFile(ctx, cr.publicLink, path.Join(dirPath, "_type_div"), "")
			if err == nil && len(content) > 0 {
				json.Unmarshal(content, &params)
			}
			break
		}
	}

	if !isDiv && depth > 0 {
		return "", nil // Non-typed subfolder: skip
	}

	// Build CSS style
	style := buildContainerStyle(&params)

	// Sort files alphabetically
	sort.Slice(files, func(i, j int) bool {
		return files[i].Name < files[j].Name
	})

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf(`<div class="oc-container" style="%s">`, style))

	// Render children
	for _, f := range files {
		// Skip hidden files and type markers
		if strings.HasPrefix(f.Name, ".") || strings.HasPrefix(f.Name, "_type_") {
			continue
		}

		childPath := path.Join(dirPath, f.Name)

		if f.IsDir {
			// Check if child directory has _type_div
			childHTML, err := cr.RenderContainer(ctx, childPath, depth+1)
			if err != nil || childHTML == "" {
				continue // Skip non-typed directories
			}
			sb.WriteString(childHTML)
		} else {
			// Render file based on extension
			html, err := cr.renderFile(ctx, childPath, f)
			if err != nil {
				continue
			}
			sb.WriteString(html)
		}
	}

	sb.WriteString(`</div>`)
	return sb.String(), nil
}

// renderFile renders a single file as HTML
func (cr *ContainerRenderer) renderFile(ctx context.Context, filePath string, info webdav.FileInfo) (string, error) {
	ext := strings.ToLower(path.Ext(info.Name))

	switch ext {
	case ".md":
		content, _, _, err := cr.client.GetFile(ctx, cr.publicLink, filePath, "")
		if err != nil {
			return "", err
		}
		// Use full renderer with tag processing (for [[directory:]], [[children]], etc.)
		dirLister := NewDirectoryAdapter(cr.client, cr.publicLink)
		page, err := cr.renderer.RenderWithContext(content, path.Dir(filePath), nil, dirLister)
		if err != nil {
			return "", err
		}
		html := string(page.HTML)
		return fmt.Sprintf(`<div class="oc-element"><div class="oc-element-content markdown-body">%s</div></div>`, html), nil

	case ".txt":
		content, _, _, err := cr.client.GetFile(ctx, cr.publicLink, filePath, "")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(`<div class="oc-element"><pre class="oc-element-content text-viewer">%s</pre></div>`, template_escape(string(content))), nil

	case ".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp":
		return fmt.Sprintf(`<div class="oc-element"><img src="/_media/%s" alt="%s" class="oc-element-content" loading="lazy"></div>`, filePath, info.Name), nil

	default:
		// Download link for unknown types
		return fmt.Sprintf(`<div class="oc-element"><a href="/_media/%s" download="%s" class="oc-download-link">📄 %s</a></div>`, filePath, info.Name, info.Name), nil
	}
}

func buildContainerStyle(p *DivParams) string {
	if p.Columns > 0 {
		gap := p.Gap
		if gap == "" {
			gap = "8px"
		}
		padding := p.Padding
		if padding == "" {
			padding = "0"
		}
		return fmt.Sprintf("display:grid;grid-template-columns:repeat(%d,1fr);gap:%s;padding:%s", p.Columns, gap, padding)
	}

	display := p.Display
	if display == "" {
		display = "flex"
	}
	direction := p.Direction
	if direction == "" {
		direction = "column"
	}
	gap := p.Gap
	if gap == "" {
		gap = "8px"
	}
	wrap := p.Wrap
	if wrap == "" {
		wrap = "nowrap"
	}
	align := p.Align
	if align == "" {
		align = "stretch"
	}
	padding := p.Padding
	if padding == "" {
		padding = "0"
	}

	return fmt.Sprintf("display:%s;flex-direction:%s;flex-wrap:%s;gap:%s;align-items:%s;padding:%s",
		display, direction, wrap, gap, align, padding)
}

func template_escape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}
