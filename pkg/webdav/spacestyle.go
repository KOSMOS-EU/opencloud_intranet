package webdav

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// SpaceStyleCache caches .style/ assets from a space
type SpaceStyleCache struct {
	client     *Client
	publicLink string
	ttl        time.Duration
	logger     zerolog.Logger

	mu       sync.RWMutex
	cache    map[string]*styleEntry
	lastLoad time.Time
	files    []FileInfo // .style/ directory listing
}

type styleEntry struct {
	content []byte
	etag    string
	loaded  time.Time
}

// NewSpaceStyleCache creates a cache for .style/ assets
func NewSpaceStyleCache(client *Client, publicLink string, ttl time.Duration, logger zerolog.Logger) *SpaceStyleCache {
	return &SpaceStyleCache{
		client:     client,
		publicLink: publicLink,
		ttl:        ttl,
		logger:     logger,
		cache:      make(map[string]*styleEntry),
	}
}

// GetFile returns a .style/ file content (cached)
func (c *SpaceStyleCache) GetFile(ctx context.Context, path string) ([]byte, string, error) {
	c.mu.RLock()
	entry, ok := c.cache[path]
	c.mu.RUnlock()

	if ok && time.Since(entry.loaded) < c.ttl {
		return entry.content, detectContentType(path), nil
	}

	// Fetch from WebDAV
	etag := ""
	if entry != nil {
		etag = entry.etag
	}

	content, newEtag, _, err := c.client.GetFile(ctx, c.publicLink, ".style/"+path, etag)
	if err != nil {
		if entry != nil {
			// Return stale cache on error
			return entry.content, detectContentType(path), nil
		}
		return nil, "", err
	}

	c.mu.Lock()
	c.cache[path] = &styleEntry{
		content: content,
		etag:    newEtag,
		loaded:  time.Now(),
	}
	c.mu.Unlock()

	return content, detectContentType(path), nil
}

// GetTemplate returns page.html from .style/
func (c *SpaceStyleCache) GetTemplate(ctx context.Context) (string, error) {
	content, _, err := c.GetFile(ctx, "page.html")
	if err != nil {
		return "", fmt.Errorf("no .style/page.html: %w", err)
	}
	return string(content), nil
}

// HasStyle checks if .style/ directory exists in the space
func (c *SpaceStyleCache) HasStyle(ctx context.Context) bool {
	c.mu.RLock()
	hasFiles := len(c.files) > 0
	fresh := time.Since(c.lastLoad) < c.ttl
	c.mu.RUnlock()

	if fresh {
		return hasFiles
	}

	files, err := c.client.ListDir(ctx, c.publicLink, ".style")
	if err != nil {
		c.logger.Debug().Err(err).Msg("no .style/ directory in space")
		return false
	}

	c.mu.Lock()
	c.files = files
	c.lastLoad = time.Now()
	c.mu.Unlock()

	return len(files) > 0
}

func detectContentType(path string) string {
	switch {
	case endsWith(path, ".css"):
		return "text/css; charset=utf-8"
	case endsWith(path, ".js"):
		return "application/javascript; charset=utf-8"
	case endsWith(path, ".html"):
		return "text/html; charset=utf-8"
	case endsWith(path, ".png"):
		return "image/png"
	case endsWith(path, ".jpg"), endsWith(path, ".jpeg"):
		return "image/jpeg"
	case endsWith(path, ".svg"):
		return "image/svg+xml"
	case endsWith(path, ".ico"):
		return "image/x-icon"
	case endsWith(path, ".woff2"):
		return "font/woff2"
	case endsWith(path, ".woff"):
		return "font/woff"
	default:
		return "application/octet-stream"
	}
}

func endsWith(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}
