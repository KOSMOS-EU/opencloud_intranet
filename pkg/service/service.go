package service

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/rs/zerolog"

	"github.com/nuTechnologies/opencloud_httpd/pkg/auth"
	"github.com/nuTechnologies/opencloud_httpd/pkg/config"
	"github.com/nuTechnologies/opencloud_httpd/pkg/render"
	tmpl "github.com/nuTechnologies/opencloud_httpd/pkg/template"
	"github.com/nuTechnologies/opencloud_httpd/pkg/webdav"
)

// siteContext holds per-site resources
type siteContext struct {
	site         *config.Site
	treeCache    *webdav.TreeCache
	contentCache *webdav.ContentCache
	styleCache   *webdav.SpaceStyleCache
	templates    *tmpl.Engine
}

// Service implements the portal HTTP service
type Service struct {
	logger       zerolog.Logger
	config       *config.Config
	sites        *config.SitesConfig
	siteMap      map[string]*siteContext
	webdavClient *webdav.Client
	renderer     *render.Renderer
	templates    *tmpl.Engine
	mux          *chi.Mux

	// Authentication
	authEnabled bool
	authHandler *auth.Handler
	authMw      *auth.Middleware
	sessions    *auth.SessionManager
}

// New creates a new portal service
func New(opts ...Option) (*Service, error) {
	options := newOptions(opts...)

	// Create WebDAV client
	webdavClient := webdav.NewClient(
		options.Config.OpenCloud.BaseURL,
		options.Logger,
	)

	// Build site contexts with caches
	siteMap := make(map[string]*siteContext)
	ttl := time.Duration(options.Config.Cache.TreeTTL) * time.Second

	if options.Sites != nil {
		for i := range options.Sites.Sites {
			site := &options.Sites.Sites[i]
			ctx := &siteContext{
				site:         site,
				treeCache:    webdav.NewTreeCache(webdavClient, site.PublicLink, ttl, options.Logger),
				contentCache: webdav.NewContentCache(ttl),
				styleCache:   webdav.NewSpaceStyleCache(webdavClient, site.PublicLink, ttl, options.Logger),
			}

			// Load site-specific templates if available
			if site.SiteID != "" {
				siteTemplateDir := filepath.Join("sites", site.SiteID, "templates")
				if _, err := os.Stat(siteTemplateDir); err == nil {
					siteEngine, err := tmpl.NewEngine(siteTemplateDir, options.Logger)
					if err != nil {
						options.Logger.Warn().Err(err).Str("site", site.SiteID).Msg("failed to load site templates")
					} else {
						ctx.templates = siteEngine
						options.Logger.Info().Str("site", site.SiteID).Msg("loaded site-specific templates")
					}
				}
			}

			siteMap[site.Domain] = ctx
		}
	}

	// Create template engine
	templateEngine, err := tmpl.NewEngine("./templates", options.Logger)
	if err != nil {
		options.Logger.Warn().Err(err).Msg("failed to load templates, using inline fallback")
		templateEngine = nil
	}

	svc := &Service{
		logger:       options.Logger,
		config:       options.Config,
		sites:        options.Sites,
		siteMap:      siteMap,
		webdavClient: webdavClient,
		renderer:     render.NewRenderer(),
		templates:    templateEngine,
	}

	// Initialize authentication if configured
	if options.Config.Auth.SessionSecret != "" {
		svc.authEnabled = true

		// Create session manager
		svc.sessions = auth.NewSessionManager(
			options.Config.Auth.SessionSecret,
			options.Config.Auth.SessionMaxAge,
			options.Config.Auth.CookieSecure,
			options.Config.Auth.SessionSliding,
		)

		// Create auth middleware
		svc.authMw = auth.NewMiddleware(options.Logger, svc.sessions)

		// Create graph client for group lookups
		graphClient := auth.NewGraphClient(options.Config.OpenCloud.BaseURL)

		// Create auth handler
		svc.authHandler = auth.NewHandler(options.Logger, svc.sessions, graphClient, options.Config.Auth.SessionSecret)

		// Register OIDC clients for sites that need auth
		for domain, siteCtx := range siteMap {
			if siteCtx.site.Auth.Required {
				// Determine OIDC settings (site-specific or global)
				issuer := siteCtx.site.Auth.OIDCIssuer
				if issuer == "" {
					issuer = options.Config.Auth.OIDCIssuer
				}
				clientID := siteCtx.site.Auth.OIDCClientID
				if clientID == "" {
					clientID = options.Config.Auth.OIDCClientID
				}
				clientSecret := siteCtx.site.Auth.OIDCClientSecret
				if clientSecret == "" {
					clientSecret = options.Config.Auth.OIDCClientSecret
				}

				if issuer == "" || clientID == "" {
					options.Logger.Warn().
						Str("domain", domain).
						Msg("auth required but OIDC not configured, skipping")
					continue
				}

				// Build redirect URL
				redirectURL := "https://" + domain + "/_auth/callback"

				// Create OIDC client
				oidcClient, err := auth.NewOIDCClient(
					options.Config.Context,
					issuer,
					clientID,
					clientSecret,
					redirectURL,
				)
				if err != nil {
					options.Logger.Error().Err(err).
						Str("domain", domain).
						Str("issuer", issuer).
						Msg("failed to create OIDC client")
					continue
				}

				// Create site auth config
				siteAuthConfig := &auth.SiteAuthConfig{
					Required:       siteCtx.site.Auth.Required,
					RequiredGroups: siteCtx.site.Auth.RequiredGroups,
					GroupMode:      siteCtx.site.Auth.GroupMode,
					PublicPaths:    siteCtx.site.Auth.PublicPaths,
				}

				// Register with handler
				svc.authHandler.RegisterSite(domain, oidcClient, siteAuthConfig)

				options.Logger.Info().
					Str("domain", domain).
					Str("issuer", issuer).
					Strs("required_groups", siteCtx.site.Auth.RequiredGroups).
					Msg("registered OIDC authentication")
			}
		}
	}

	// Setup router
	svc.mux = chi.NewRouter()
	svc.setupMiddleware()
	svc.setupRoutes()

	return svc, nil
}

func (s *Service) setupMiddleware() {
	s.mux.Use(middleware.RequestID)
	s.mux.Use(middleware.RealIP)
	s.mux.Use(middleware.Recoverer)
	s.mux.Use(middleware.Compress(5))
	s.mux.Use(s.loggerMiddleware)

	// IP allowlist middleware (if configured)
	if s.config != nil && s.config.Security.AllowedIPs != "" {
		s.mux.Use(s.ipAllowlistMiddleware)
	}
}

func (s *Service) setupRoutes() {
	// Auth routes (if auth is enabled)
	if s.authHandler != nil {
		s.mux.Get("/_auth/login", s.authHandler.HandleLogin)
		s.mux.Get("/_auth/callback", s.authHandler.HandleCallback)
		s.mux.Get("/_auth/logout", s.authHandler.HandleLogout)
		s.mux.Get("/_auth/userinfo", s.authHandler.HandleUserInfo)
	}

	// Static assets - always public
	s.mux.Get("/static/*", s.handleStatic)

	// Health endpoint - always public
	s.mux.Get("/_health", s.handleHealth)

	// Sitemap
	s.mux.Get("/_sitemap.xml", s.handleSitemap)

	// Cache refresh
	s.mux.Post("/_refresh", s.handleRefresh)

	// Media proxy
	s.mux.Get("/_media/*", s.handleMedia)

	// Space style assets (from .style/ in space)
	s.mux.Get("/_style/*", s.handleSpaceStyle)

	// Wiki pages (catch-all) - with auth middleware
	s.mux.Group(func(r chi.Router) {
		if s.authEnabled {
			r.Use(s.authMiddleware)
		}
		r.Get("/*", s.handlePage)
	})
}

// authMiddleware applies site-specific authentication
func (s *Service) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		siteCtx := s.getSiteContext(r.Host)
		if siteCtx == nil || s.authMw == nil {
			next.ServeHTTP(w, r)
			return
		}

		// Build auth config from site settings
		authConfig := &auth.SiteAuthConfig{
			Required:       siteCtx.site.Auth.Required,
			RequiredGroups: siteCtx.site.Auth.RequiredGroups,
			GroupMode:      siteCtx.site.Auth.GroupMode,
			PublicPaths:    siteCtx.site.Auth.PublicPaths,
		}

		// Apply site's auth requirements
		s.authMw.RequireAuth(authConfig)(next).ServeHTTP(w, r)
	})
}

// ServeHTTP implements http.Handler
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Service) loggerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.logger.Debug().
			Str("method", r.Method).
			Str("path", r.URL.Path).
			Str("host", r.Host).
			Msg("request")
		next.ServeHTTP(w, r)
	})
}

func (s *Service) ipAllowlistMiddleware(next http.Handler) http.Handler {
	// TODO: Implement IP allowlist parsing and checking
	return next
}

// getSiteContext returns the site context for the given host
func (s *Service) getSiteContext(host string) *siteContext {
	// Remove port if present
	if idx := strings.Index(host, ":"); idx != -1 {
		host = host[:idx]
	}
	return s.siteMap[host]
}

// Handler implementations

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Service) handleStatic(w http.ResponseWriter, r *http.Request) {
	// Extract the file path from URL
	filePath := strings.TrimPrefix(r.URL.Path, "/static/")

	siteCtx := s.getSiteContext(r.Host)

	// Try site-specific static file first
	if siteCtx != nil && siteCtx.site.SiteID != "" {
		siteStaticPath := filepath.Join("sites", siteCtx.site.SiteID, "static", filePath)
		if _, err := os.Stat(siteStaticPath); err == nil {
			http.ServeFile(w, r, siteStaticPath)
			return
		}
	}

	// Fallback to default static directory
	defaultStaticPath := filepath.Join("static", filePath)
	if _, err := os.Stat(defaultStaticPath); err == nil {
		http.ServeFile(w, r, defaultStaticPath)
		return
	}

	http.NotFound(w, r)
}

func (s *Service) handleSpaceStyle(w http.ResponseWriter, r *http.Request) {
	siteCtx := s.getSiteContext(r.Host)
	if siteCtx == nil || siteCtx.styleCache == nil {
		http.NotFound(w, r)
		return
	}

	filePath := strings.TrimPrefix(r.URL.Path, "/_style/")
	content, contentType, err := siteCtx.styleCache.GetFile(r.Context(), filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(content)
}

func (s *Service) handleSitemap(w http.ResponseWriter, r *http.Request) {
	siteCtx := s.getSiteContext(r.Host)
	if siteCtx == nil {
		http.Error(w, "Site not configured", http.StatusNotFound)
		return
	}

	tree, err := siteCtx.treeCache.GetTree(r.Context())
	if err != nil {
		s.logger.Error().Err(err).Msg("failed to get tree for sitemap")
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/xml")
	w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>`))
	w.Write([]byte(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`))

	baseURL := s.config.OpenCloud.BaseURL
	if siteCtx.site.Domain != "" {
		baseURL = "https://" + siteCtx.site.Domain
	}

	var writeURLs func(node *webdav.NavNode)
	writeURLs = func(node *webdav.NavNode) {
		if !node.IsDir || node.HasIndex {
			w.Write([]byte(`<url><loc>` + baseURL + node.Path + `</loc></url>`))
		}
		for _, child := range node.Children {
			writeURLs(child)
		}
	}

	if tree != nil {
		writeURLs(tree)
	}

	w.Write([]byte(`</urlset>`))
}

func (s *Service) handleRefresh(w http.ResponseWriter, r *http.Request) {
	// Verify refresh token
	if s.config != nil && s.config.Cache.RefreshToken != "" {
		token := r.Header.Get("X-Refresh-Token")
		if token != s.config.Cache.RefreshToken {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
	}

	// Refresh all site caches
	for domain, siteCtx := range s.siteMap {
		siteCtx.treeCache.InvalidateAll()
		siteCtx.contentCache.InvalidateAll()
		s.logger.Info().Str("domain", domain).Msg("cache invalidated")
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "refreshed"})
}

func (s *Service) handleMedia(w http.ResponseWriter, r *http.Request) {
	siteCtx := s.getSiteContext(r.Host)
	if siteCtx == nil {
		http.Error(w, "Site not configured", http.StatusNotFound)
		return
	}

	// Extract path: /_media/path/to/image.png
	mediaPath := strings.TrimPrefix(r.URL.Path, "/_media")
	mediaPath = strings.TrimPrefix(mediaPath, "/")

	// Fetch from WebDAV
	content, etag, _, err := s.webdavClient.GetFile(r.Context(), siteCtx.site.PublicLink, mediaPath, "")
	if err != nil {
		s.logger.Debug().Err(err).Str("path", mediaPath).Msg("media not found")
		http.Error(w, "Not Found", http.StatusNotFound)
		return
	}

	// TODO: Image transformation (w, h, fit params)

	// Detect content type
	contentType := http.DetectContentType(content)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("ETag", `"`+etag+`"`)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(content)
}

func (s *Service) handlePage(w http.ResponseWriter, r *http.Request) {
	siteCtx := s.getSiteContext(r.Host)
	if siteCtx == nil {
		http.Error(w, "Site not configured for: "+r.Host, http.StatusNotFound)
		return
	}

	urlPath := r.URL.Path
	if urlPath == "/" {
		urlPath = "/index"
	}

	// Check if this path is a _type_div container directory
	dirPath := strings.TrimPrefix(urlPath, "/")
	if dirPath == "index" {
		dirPath = ""
	}
	containerHTML, containerErr := s.tryRenderContainer(r.Context(), siteCtx, dirPath)

	var page *render.RenderedPage
	var etag string

	if containerErr == nil && containerHTML != "" {
		// Container rendering succeeded
		page = &render.RenderedPage{
			HTML:  template.HTML(containerHTML),
			Title: strings.Replace(filepath.Base(dirPath), "-", " ", -1),
		}
		etag = "container"
	} else {
		// Fallback: standard markdown page rendering
		filePath := strings.TrimPrefix(urlPath, "/") + ".md"
		var content []byte
		var err error
		content, etag, _, err = s.getContent(r.Context(), siteCtx, filePath)
		if err != nil {
			// Try as directory with index.md
			filePath = strings.TrimPrefix(urlPath, "/") + "/index.md"
			content, etag, _, err = s.getContent(r.Context(), siteCtx, filePath)
			if err != nil {
				// Try as directory with seite.md
				filePath = strings.TrimPrefix(urlPath, "/") + "/seite.md"
				content, etag, _, err = s.getContent(r.Context(), siteCtx, filePath)
				if err != nil {
					// Final fallback: serve as static file (HTML/JS/CSS/media)
					s.handleStaticPage(w, r, siteCtx)
					return
				}
			}
		}

		treeAdapter := render.NewTreeAdapter(siteCtx.treeCache)
		dirAdapter := render.NewDirectoryAdapter(s.webdavClient, siteCtx.site.PublicLink)
		var renderErr error
		page, renderErr = s.renderer.RenderWithContext(content, urlPath, treeAdapter, dirAdapter)
		if renderErr != nil {
			s.logger.Error().Err(renderErr).Str("path", urlPath).Msg("render failed")
			http.Error(w, "Render error", http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("ETag", `"`+etag+`"`)
	// CSP: Allow only local scripts, no inline scripts, no eval
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; font-src 'self'")

	siteName := siteCtx.site.SiteName
	if siteName == "" {
		siteName = "Portal"
	}

	pageTitle := page.Title
	if pageTitle == "" {
		pageTitle = siteName
	}

	// Build navigation items from tree
	tree, _ := siteCtx.treeCache.GetTree(r.Context())
	var navItems []*tmpl.NavItem
	if tree != nil {
		for _, child := range tree.Children {
			navItems = append(navItems, &tmpl.NavItem{
				Path:   child.Path,
				Title:  child.Title,
				Active: strings.HasPrefix(urlPath, child.Path),
			})
		}
	}

	// Choose template engine: space .style/ → site-specific → default
	templateEngine := siteCtx.templates
	if templateEngine == nil {
		templateEngine = s.templates
	}

	// Try loading template from space .style/page.html (overrides local templates)
	if siteCtx.styleCache != nil {
		if spaceTemplate, err := siteCtx.styleCache.GetTemplate(r.Context()); err == nil {
			if eng, engErr := tmpl.NewEngineFromString("page.html", spaceTemplate, s.logger); engErr == nil {
				templateEngine = eng
			}
		}
	}

	// Try template engine
	if templateEngine != nil {
		// Get user info from session (if available)
		var userInfo tmpl.UserInfo
		if s.sessions != nil {
			if sessionData, err := s.sessions.Get(r); err == nil && sessionData != nil {
				userInfo.LoggedIn = true
				userInfo.DisplayName = sessionData.DisplayName
				userInfo.Email = sessionData.Email
				// Calculate session expiry
				expiry := sessionData.CreatedAt.Add(time.Duration(s.sessions.MaxAge()) * time.Second)
				userInfo.SessionExpiry = expiry.Format("15:04")
			}
		}

		data := &tmpl.PageData{
			SiteName:     siteName,
			SiteSubtitle: siteCtx.site.SiteSubtitle,
			LogoURL:      siteCtx.site.LogoURL,
			CustomCSS:    template.CSS(siteCtx.site.CustomCSS),
			FooterHTML:   template.HTML(siteCtx.site.FooterHTML),
			PageTitle:    pageTitle,
			Content:      template.HTML(page.HTML),
			NavItems:     navItems,
			User:         userInfo,
			AuthURL:      "/_auth/login?return=" + r.URL.Path,
			LogoutURL:    "/_auth/logout",
		}

		html, err := templateEngine.RenderPage(data)
		if err != nil {
			s.logger.Error().Err(err).Msg("template render failed, using fallback")
		} else {
			w.Write(html)
			return
		}
	}

	// Fallback: inline HTML (for backwards compatibility)
	s.renderInlineHTML(w, siteCtx, siteName, pageTitle, page.HTML, navItems)
}

// renderInlineHTML renders using inline HTML (fallback when templates unavailable)
func (s *Service) renderInlineHTML(w http.ResponseWriter, siteCtx *siteContext, siteName, pageTitle string, content template.HTML, navItems []*tmpl.NavItem) {
	w.Write([]byte(`<!DOCTYPE html>
<html lang="de">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>` + pageTitle + ` - ` + siteName + `</title>
    <link rel="stylesheet" href="/static/css/main.css">
</head>
<body>
    <header class="site-header">
        <h1>` + siteName + `</h1>`))

	if siteCtx.site.SiteSubtitle != "" {
		w.Write([]byte(`<p class="site-subtitle">` + siteCtx.site.SiteSubtitle + `</p>`))
	}

	w.Write([]byte(`</header>
    <nav class="main-nav">`))

	for _, item := range navItems {
		w.Write([]byte(`<a href="` + item.Path + `">` + item.Title + `</a>`))
	}

	w.Write([]byte(`</nav>
    <article>
` + string(content) + `
    </article>
    <footer class="site-footer">`))

	if siteCtx.site.FooterHTML != "" {
		w.Write([]byte(siteCtx.site.FooterHTML))
	}

	w.Write([]byte(`</footer>
    <script defer src="/static/js/main.js"></script>
</body>
</html>`))
}

// getContent fetches content with caching
func (s *Service) getContent(ctx context.Context, siteCtx *siteContext, filePath string) ([]byte, string, bool, error) {
	// Check cache
	cached, cachedEtag, exists := siteCtx.contentCache.Get(siteCtx.site.PublicLink, filePath)

	// Conditional fetch
	content, newEtag, modified, err := s.webdavClient.GetFile(ctx, siteCtx.site.PublicLink, filePath, cachedEtag)
	if err != nil {
		if exists {
			// Use stale cache on error
			return cached, cachedEtag, false, nil
		}
		return nil, "", false, err
	}

	if !modified {
		// Cache still valid
		return cached, cachedEtag, false, nil
	}

	// Update cache
	siteCtx.contentCache.Set(siteCtx.site.PublicLink, filePath, content, newEtag)
	return content, newEtag, true, nil
}

// handleStaticPage serves static files (HTML/JS/CSS/media) directly from WebDAV.
// Used for sites with mode: "static" — classic reverse proxy behavior.
func (s *Service) handleStaticPage(w http.ResponseWriter, r *http.Request, siteCtx *siteContext) {
	urlPath := r.URL.Path
	if urlPath == "/" {
		urlPath = "/index.html"
	}

	filePath := strings.TrimPrefix(urlPath, "/")
	content, etag, _, err := s.getContent(r.Context(), siteCtx, filePath)
	if err != nil || len(content) == 0 {
		// Try with index.html for directory paths — ein WebDAV-GET auf
		// einen Ordner liefert 200 mit leerem Body, keinen Fehler
		if !strings.Contains(filepath.Base(filePath), ".") {
			dirIndex := filepath.Join(filePath, "index.html")
			dirContent, dirEtag, _, dirErr := s.getContent(r.Context(), siteCtx, dirIndex)
			if dirErr == nil && len(dirContent) > 0 {
				filePath, content, etag, err = dirIndex, dirContent, dirEtag, nil
			}
		}
		if err != nil {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}
	}

	// ETag conditional response
	if r.Header.Get("If-None-Match") == `"`+etag+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	// Content-Type from extension
	ext := filepath.Ext(filePath)
	mimeTypes := map[string]string{
		".html": "text/html; charset=utf-8",
		".htm":  "text/html; charset=utf-8",
		".css":  "text/css; charset=utf-8",
		".js":   "application/javascript; charset=utf-8",
		".mjs":  "application/javascript; charset=utf-8",
		".json": "application/json; charset=utf-8",
		".svg":  "image/svg+xml",
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".jpeg": "image/jpeg",
		".gif":  "image/gif",
		".webp": "image/webp",
		".ico":  "image/x-icon",
		".woff": "font/woff",
		".woff2": "font/woff2",
		".ttf":  "font/ttf",
		".pdf":  "application/pdf",
		".xml":  "application/xml",
		".txt":  "text/plain; charset=utf-8",
		".md":   "text/plain; charset=utf-8",
	}
	ct := mimeTypes[ext]
	if ct == "" {
		ct = "application/octet-stream"
	}

	w.Header().Set("Content-Type", ct)
	w.Header().Set("ETag", `"`+etag+`"`)
	// Static assets get longer cache, HTML gets short cache
	if ext == ".html" || ext == ".htm" || ext == "" {
		w.Header().Set("Cache-Control", "public, max-age=60")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Write(content)
}

// tryRenderContainer attempts to render a directory as a _type_div container
func (s *Service) tryRenderContainer(ctx context.Context, siteCtx *siteContext, dirPath string) (string, error) {
	// Check if directory has _type_div
	files, err := s.webdavClient.ListDir(ctx, siteCtx.site.PublicLink, dirPath)
	if err != nil {
		return "", err
	}

	hasTypeDiv := false
	for _, f := range files {
		if f.Name == "_type_div" {
			hasTypeDiv = true
			break
		}
	}

	if !hasTypeDiv {
		return "", fmt.Errorf("no _type_div")
	}

	cr := render.NewContainerRenderer(s.webdavClient, siteCtx.site.PublicLink, s.renderer)
	return cr.RenderContainer(ctx, dirPath, 0)
}
