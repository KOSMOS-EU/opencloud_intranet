package webdav

import (
	"sync"
	"time"
)

// ContentCache stores file contents with ETags for conditional fetching
type ContentCache struct {
	mu      sync.RWMutex
	entries map[string]*cacheEntry
	maxAge  time.Duration
}

type cacheEntry struct {
	content []byte
	etag    string
	addedAt time.Time
}

// NewContentCache creates a new content cache
func NewContentCache(maxAge time.Duration) *ContentCache {
	return &ContentCache{
		entries: make(map[string]*cacheEntry),
		maxAge:  maxAge,
	}
}

// cacheKey creates a unique key for publicLink + path
func cacheKey(publicLink, path string) string {
	return publicLink + ":" + path
}

// Get retrieves cached content and ETag
func (c *ContentCache) Get(publicLink, path string) (content []byte, etag string, exists bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	key := cacheKey(publicLink, path)
	entry, ok := c.entries[key]
	if !ok {
		return nil, "", false
	}

	// Check if entry is too old (optional staleness check)
	if c.maxAge > 0 && time.Since(entry.addedAt) > c.maxAge {
		return entry.content, entry.etag, true // Return but marked as potentially stale
	}

	return entry.content, entry.etag, true
}

// Set stores content with its ETag
func (c *ContentCache) Set(publicLink, path string, content []byte, etag string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := cacheKey(publicLink, path)
	c.entries[key] = &cacheEntry{
		content: content,
		etag:    etag,
		addedAt: time.Now(),
	}
}

// Invalidate removes a specific entry
func (c *ContentCache) Invalidate(publicLink, path string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	key := cacheKey(publicLink, path)
	delete(c.entries, key)
}

// InvalidateAll clears the entire cache
func (c *ContentCache) InvalidateAll() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries = make(map[string]*cacheEntry)
}

// Size returns the number of cached entries
func (c *ContentCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.entries)
}
