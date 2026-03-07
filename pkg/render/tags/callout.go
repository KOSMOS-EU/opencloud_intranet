package tags

import (
	"strings"
)

// Callout base structure for info/warning/tip/danger boxes
type calloutTag struct {
	name  string
	icon  string
	class string
}

func (t *calloutTag) Name() string { return t.name }

func (t *calloutTag) Render(arg string, attrs map[string]string, currentPath string) string {
	title := attrs["title"]
	text := attrs["text"]
	if text == "" {
		text = arg
	}

	var html strings.Builder
	html.WriteString(`<div class="callout callout-` + t.class + `">`)
	html.WriteString(`<span class="callout-icon">` + t.icon + `</span>`)
	html.WriteString(`<div class="callout-content">`)

	if title != "" {
		html.WriteString(`<strong class="callout-title">` + escapeHTML(title) + `</strong>`)
	}

	if text != "" {
		html.WriteString(`<p>` + escapeHTML(text) + `</p>`)
	}

	html.WriteString(`</div></div>`)
	return html.String()
}

// InfoTag renders info callout boxes
type InfoTag struct{ calloutTag }

func (t *InfoTag) Name() string { return "info" }

func NewInfoTag() *InfoTag {
	return &InfoTag{calloutTag{name: "info", icon: "ℹ️", class: "info"}}
}

func (t *InfoTag) Render(arg string, attrs map[string]string, currentPath string) string {
	t.calloutTag = calloutTag{name: "info", icon: "ℹ️", class: "info"}
	return t.calloutTag.Render(arg, attrs, currentPath)
}

// WarningTag renders warning callout boxes
type WarningTag struct{ calloutTag }

func (t *WarningTag) Name() string { return "warning" }

func (t *WarningTag) Render(arg string, attrs map[string]string, currentPath string) string {
	t.calloutTag = calloutTag{name: "warning", icon: "⚠️", class: "warning"}
	return t.calloutTag.Render(arg, attrs, currentPath)
}

// TipTag renders tip callout boxes
type TipTag struct{ calloutTag }

func (t *TipTag) Name() string { return "tip" }

func (t *TipTag) Render(arg string, attrs map[string]string, currentPath string) string {
	t.calloutTag = calloutTag{name: "tip", icon: "💡", class: "tip"}
	return t.calloutTag.Render(arg, attrs, currentPath)
}

// DangerTag renders danger callout boxes
type DangerTag struct{ calloutTag }

func (t *DangerTag) Name() string { return "danger" }

func (t *DangerTag) Render(arg string, attrs map[string]string, currentPath string) string {
	t.calloutTag = calloutTag{name: "danger", icon: "🚨", class: "danger"}
	return t.calloutTag.Render(arg, attrs, currentPath)
}
