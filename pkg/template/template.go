package template

import (
	"bytes"
	"html/template"
	"io/fs"
	"path/filepath"
	"sync"

	"github.com/rs/zerolog"
)

// NavItem represents a navigation item
type NavItem struct {
	Path     string
	Title    string
	Active   bool
	Children []*NavItem
}

// Breadcrumb represents a breadcrumb entry
type Breadcrumb struct {
	Path  string
	Title string
}

// UserInfo contains user data for display
type UserInfo struct {
	LoggedIn      bool
	DisplayName   string
	Email         string
	SessionExpiry string // Formatted expiry time
}

// PageData contains all data for rendering a page
type PageData struct {
	// Site info
	SiteName     string
	SiteSubtitle string
	LogoURL      string
	CustomCSS    template.CSS
	FooterHTML   template.HTML

	// Page info
	PageTitle string
	Content   template.HTML

	// Navigation
	NavItems    []*NavItem
	NavTree     []*NavItem
	Breadcrumbs []Breadcrumb
	ShowSidebar bool
	ShowTOC     bool

	// User info (auth)
	User     UserInfo
	AuthURL  string // /_auth/login
	LogoutURL string // /_auth/logout
}

// Engine handles HTML template rendering
type Engine struct {
	templates *template.Template
	logger    zerolog.Logger
	mu        sync.RWMutex
}

// NewEngine creates a new template engine
func NewEngine(templateDir string, logger zerolog.Logger) (*Engine, error) {
	e := &Engine{
		logger: logger,
	}

	if err := e.loadTemplates(templateDir); err != nil {
		return nil, err
	}

	return e, nil
}

// loadTemplates loads all templates from the directory
func (e *Engine) loadTemplates(dir string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	tmpl := template.New("")

	// Walk the template directory
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || filepath.Ext(path) != ".html" {
			return nil
		}

		// Get relative name
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		// Parse the template
		_, err = tmpl.New(name).ParseFiles(path)
		if err != nil {
			e.logger.Error().Err(err).Str("template", name).Msg("failed to parse template")
			return err
		}

		e.logger.Debug().Str("template", name).Msg("loaded template")
		return nil
	})

	if err != nil {
		return err
	}

	e.templates = tmpl
	return nil
}

// Render executes a template with the given data
func (e *Engine) Render(name string, data *PageData) ([]byte, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var buf bytes.Buffer
	if err := e.templates.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// RenderPage is a convenience method for rendering the main page template
func (e *Engine) RenderPage(data *PageData) ([]byte, error) {
	return e.Render("page.html", data)
}

// NewEngineFromString creates a template engine from raw HTML content
func NewEngineFromString(name, content string, logger zerolog.Logger) (*Engine, error) {
	tmpl := template.New("")
	if _, err := tmpl.New(name).Parse(content); err != nil {
		return nil, err
	}
	logger.Debug().Str("template", name).Msg("loaded template from string")
	return &Engine{templates: tmpl, logger: logger}, nil
}

// LoadFromString loads a template from raw HTML content
func (e *Engine) LoadFromString(name, content string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	tmpl := template.New("")
	if _, err := tmpl.New(name).Parse(content); err != nil {
		return err
	}
	e.templates = tmpl
	e.logger.Info().Str("template", name).Msg("loaded template from string")
	return nil
}

// Reload reloads all templates (useful for development)
func (e *Engine) Reload(templateDir string) error {
	return e.loadTemplates(templateDir)
}
