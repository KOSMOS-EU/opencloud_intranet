package tags

import (
	"fmt"
	"html"
	"path"
	"strings"
)

// DirectoryTag renders a directory listing: [[directory:path]]
// Lists actual files (PDFs, docs, etc.) from WebDAV, not just markdown pages
type DirectoryTag struct{}

func (t *DirectoryTag) Name() string {
	return "directory"
}

func (t *DirectoryTag) Render(arg string, attrs map[string]string, currentPath string) string {
	// Will be rendered with context in RenderWithContext
	return "<!-- directory:" + html.EscapeString(arg) + " -->"
}

func (t *DirectoryTag) RenderWithContext(arg string, attrs map[string]string, ctx *RenderContext) string {
	if ctx == nil || ctx.DirLister == nil {
		return `<p class="error">Directory listing not available</p>`
	}

	// The arg is the WebDAV path (e.g., "Dokumente/Beispiel")
	targetPath := arg
	if targetPath == "" {
		return `<p class="error">Kein Verzeichnis angegeben</p>`
	}

	// List files from WebDAV
	files, err := ctx.DirLister.ListFiles(targetPath)
	if err != nil {
		return `<p class="error">Verzeichnis nicht gefunden: ` + html.EscapeString(targetPath) + `</p>`
	}

	if len(files) == 0 {
		return `<p class="empty">Keine Dateien in diesem Verzeichnis.</p>`
	}

	// Build HTML list
	var sb strings.Builder
	sb.WriteString(`<div class="directory-listing">`)
	sb.WriteString(`<ul class="file-list">`)

	for _, file := range files {
		icon := getFileIcon(file.Name, file.IsDir)

		sb.WriteString(`<li class="file-item`)
		if file.IsDir {
			sb.WriteString(` is-dir`)
		}
		sb.WriteString(`">`)
		sb.WriteString(`<span class="file-icon">`)
		sb.WriteString(icon)
		sb.WriteString(`</span>`)
		sb.WriteString(`<a href="`)
		sb.WriteString(html.EscapeString(file.Path))
		sb.WriteString(`"`)
		if !file.IsDir {
			sb.WriteString(` target="_blank" download`)
		}
		sb.WriteString(`>`)
		sb.WriteString(html.EscapeString(file.Name))
		sb.WriteString(`</a>`)

		// Show file size for files
		if !file.IsDir && file.Size > 0 {
			sb.WriteString(`<span class="file-size">`)
			sb.WriteString(formatFileSize(file.Size))
			sb.WriteString(`</span>`)
		}

		sb.WriteString(`</li>`)
	}

	sb.WriteString(`</ul></div>`)
	return sb.String()
}

// getFileIcon returns an emoji icon based on file extension
func getFileIcon(name string, isDir bool) string {
	if isDir {
		return "📁"
	}

	ext := strings.ToLower(path.Ext(name))
	switch ext {
	case ".pdf":
		return "📕"
	case ".doc", ".docx", ".odt":
		return "📝"
	case ".xls", ".xlsx", ".ods":
		return "📊"
	case ".ppt", ".pptx", ".odp":
		return "📽️"
	case ".zip", ".tar", ".gz", ".rar", ".7z":
		return "📦"
	case ".jpg", ".jpeg", ".png", ".gif", ".svg", ".webp":
		return "🖼️"
	case ".mp3", ".wav", ".ogg", ".flac":
		return "🎵"
	case ".mp4", ".avi", ".mkv", ".webm":
		return "🎬"
	case ".txt", ".md":
		return "📄"
	default:
		return "📄"
	}
}

// formatFileSize formats bytes to human-readable string
func formatFileSize(bytes int64) string {
	const (
		KB = 1024
		MB = KB * 1024
		GB = MB * 1024
	)

	switch {
	case bytes >= GB:
		return fmt.Sprintf("%.1f GB", float64(bytes)/float64(GB))
	case bytes >= MB:
		return fmt.Sprintf("%.1f MB", float64(bytes)/float64(MB))
	case bytes >= KB:
		return fmt.Sprintf("%.0f KB", float64(bytes)/float64(KB))
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// ChildrenTag renders child pages of current page: [[children]]
type ChildrenTag struct{}

func (t *ChildrenTag) Name() string {
	return "children"
}

func (t *ChildrenTag) Render(arg string, attrs map[string]string, currentPath string) string {
	return "<!-- children -->"
}

func (t *ChildrenTag) RenderWithContext(arg string, attrs map[string]string, ctx *RenderContext) string {
	if ctx == nil || ctx.Tree == nil {
		return `<p class="error">Children listing not available</p>`
	}

	// Get children of current path
	children := ctx.Tree.GetChildren(ctx.CurrentPath)
	if len(children) == 0 {
		return "" // No children, render nothing
	}

	// Build HTML list
	var sb strings.Builder
	sb.WriteString(`<div class="children-listing">`)
	sb.WriteString(`<ul class="children-list">`)

	for _, child := range children {
		title := child.Title
		if title == "" {
			title = path.Base(child.Path)
		}

		sb.WriteString(`<li class="child-item">`)
		sb.WriteString(`<a href="`)
		sb.WriteString(html.EscapeString(child.Path))
		sb.WriteString(`">`)
		sb.WriteString(html.EscapeString(title))
		sb.WriteString(`</a>`)

		if child.Description != "" {
			sb.WriteString(`<p class="child-desc">`)
			sb.WriteString(html.EscapeString(child.Description))
			sb.WriteString(`</p>`)
		}

		sb.WriteString(`</li>`)
	}

	sb.WriteString(`</ul></div>`)
	return sb.String()
}

// TaggedTag renders pages with a specific tag: [[tagged:tagname]]
type TaggedTag struct{}

func (t *TaggedTag) Name() string {
	return "tagged"
}

func (t *TaggedTag) Render(arg string, attrs map[string]string, currentPath string) string {
	return "<!-- tagged:" + html.EscapeString(arg) + " -->"
}

func (t *TaggedTag) RenderWithContext(arg string, attrs map[string]string, ctx *RenderContext) string {
	if ctx == nil || ctx.Tree == nil || arg == "" {
		return `<p class="error">Tagged listing not available</p>`
	}

	nodes := ctx.Tree.GetByTag(arg)
	if len(nodes) == 0 {
		return `<p class="empty">Keine Seiten mit Tag "` + html.EscapeString(arg) + `" gefunden.</p>`
	}

	// Build HTML list
	var sb strings.Builder
	sb.WriteString(`<div class="tagged-listing">`)
	sb.WriteString(`<h3>Seiten mit Tag "`)
	sb.WriteString(html.EscapeString(arg))
	sb.WriteString(`"</h3>`)
	sb.WriteString(`<ul class="tagged-list">`)

	for _, node := range nodes {
		title := node.Title
		if title == "" {
			title = path.Base(node.Path)
		}

		sb.WriteString(`<li class="tagged-item">`)
		sb.WriteString(`<a href="`)
		sb.WriteString(html.EscapeString(node.Path))
		sb.WriteString(`">`)
		sb.WriteString(html.EscapeString(title))
		sb.WriteString(`</a>`)

		if node.Description != "" {
			sb.WriteString(`<p class="tagged-desc">`)
			sb.WriteString(html.EscapeString(node.Description))
			sb.WriteString(`</p>`)
		}

		sb.WriteString(`</li>`)
	}

	sb.WriteString(`</ul></div>`)
	return sb.String()
}
