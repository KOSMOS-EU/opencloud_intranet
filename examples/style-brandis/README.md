# Brandis Intranet Style

Example `.style/` directory for the Brandis Intranet space.

## Usage

Upload this directory structure to `.style/` in your OpenCloud space:

```
.style/
  page.html          ← Go html/template (layout)
  css/main.css        ← Styles (Brandis theme + container styles)
  js/main.js          ← Mobile nav toggle + client scripts
  images/
    logo-brandis.png  ← Your logo
```

The httpd automatically loads templates and assets from `.style/` in the space,
serving them via `/_style/*` routes. No image rebuild needed for style changes.

## Template Variables

| Variable | Description |
|----------|-------------|
| `{{.SiteName}}` | Site name from sites.yaml |
| `{{.SiteSubtitle}}` | Site subtitle |
| `{{.LogoURL}}` | Logo URL |
| `{{.PageTitle}}` | Current page title |
| `{{.Content}}` | Rendered HTML content |
| `{{.NavItems}}` | Top navigation items (Path, Title, Active) |
| `{{.NavTree}}` | Sidebar tree navigation |
| `{{.User}}` | User info (LoggedIn, DisplayName, Email, SessionExpiry) |
| `{{.FooterHTML}}` | Footer HTML from sites.yaml |
| `{{.CustomCSS}}` | Inline CSS from sites.yaml |

## Container CSS Classes

| Class | Description |
|-------|-------------|
| `.oc-container` | Flex/grid container from `_type_div` |
| `.oc-element` | Content element frame |
| `.oc-element-content` | Element content area |
| `.oc-element-content.markdown-body` | Markdown rendered content |
| `.oc-download-link` | File download link |
