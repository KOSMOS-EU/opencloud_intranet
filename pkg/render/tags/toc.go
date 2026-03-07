package tags

// TocTag renders a table of contents placeholder
// The actual TOC is generated client-side from headings
type TocTag struct{}

func (t *TocTag) Name() string { return "toc" }

func (t *TocTag) Render(arg string, attrs map[string]string, currentPath string) string {
	return `<div id="toc" class="toc">
	<nav aria-label="Inhaltsverzeichnis">
		<h2>Inhalt</h2>
		<div class="toc-content"></div>
	</nav>
</div>`
}
