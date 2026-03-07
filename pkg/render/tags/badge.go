package tags

// BadgeTag renders inline badges/labels
// Syntax: [[badge text="Active" color="green"]]
type BadgeTag struct{}

func (t *BadgeTag) Name() string { return "badge" }

func (t *BadgeTag) Render(arg string, attrs map[string]string, currentPath string) string {
	text := attrs["text"]
	if text == "" {
		text = arg
	}
	if text == "" {
		return "<!-- badge: missing text -->"
	}

	color := attrs["color"]
	if color == "" {
		color = "gray"
	}

	// Map common color names to CSS classes
	validColors := map[string]bool{
		"gray": true, "grey": true,
		"red": true, "green": true, "blue": true,
		"yellow": true, "orange": true, "purple": true,
		"pink": true, "teal": true, "cyan": true,
	}

	colorClass := "gray"
	if validColors[color] {
		colorClass = color
	}

	return `<span class="badge badge-` + colorClass + `">` + escapeHTML(text) + `</span>`
}
