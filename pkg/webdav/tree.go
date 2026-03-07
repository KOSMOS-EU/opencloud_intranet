package webdav

import (
	"context"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// TreeCache maintains a cached navigation tree for a site
type TreeCache struct {
	mu          sync.RWMutex
	client      *Client
	publicLink  string
	root        *NavNode
	byPath      map[string]*NavNode
	byTag       map[string][]*NavNode
	lastRefresh time.Time
	ttl         time.Duration
	logger      zerolog.Logger
}

// NavNode represents a page or directory in the navigation tree
type NavNode struct {
	Path        string     // URL path (e.g., "/it/vpn")
	FilePath    string     // WebDAV path (e.g., "it/vpn.md")
	Name        string     // Filename without extension
	Title       string     // From frontmatter or filename
	Description string     // From frontmatter
	Tags        []string   // From frontmatter
	Author      string     // From frontmatter
	Date        time.Time  // From frontmatter
	IsDir       bool       // Is this a directory?
	HasIndex    bool       // Does this directory have an index.md?
	Children    []*NavNode // Child pages/directories
	Parent      *NavNode   // Parent node
	ETag        string     // For cache validation
}

// NewTreeCache creates a new tree cache for a public link
func NewTreeCache(client *Client, publicLink string, ttl time.Duration, logger zerolog.Logger) *TreeCache {
	return &TreeCache{
		client:     client,
		publicLink: publicLink,
		byPath:     make(map[string]*NavNode),
		byTag:      make(map[string][]*NavNode),
		ttl:        ttl,
		logger:     logger,
	}
}

// GetTree returns the navigation tree, refreshing if needed
func (t *TreeCache) GetTree(ctx context.Context) (*NavNode, error) {
	t.mu.RLock()
	needsRefresh := t.root == nil || time.Since(t.lastRefresh) > t.ttl
	t.mu.RUnlock()

	if needsRefresh {
		if err := t.Refresh(ctx); err != nil {
			// If we have a stale tree, return it
			t.mu.RLock()
			defer t.mu.RUnlock()
			if t.root != nil {
				t.logger.Warn().Err(err).Msg("using stale tree cache")
				return t.root, nil
			}
			return nil, err
		}
	}

	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.root, nil
}

// Refresh rebuilds the tree from WebDAV
func (t *TreeCache) Refresh(ctx context.Context) error {
	t.logger.Info().Str("publicLink", t.publicLink).Msg("refreshing tree cache")

	root, err := t.buildTree(ctx, "", nil)
	if err != nil {
		return err
	}

	// Build indexes
	byPath := make(map[string]*NavNode)
	byTag := make(map[string][]*NavNode)
	t.indexNode(root, byPath, byTag)

	t.mu.Lock()
	defer t.mu.Unlock()

	t.root = root
	t.byPath = byPath
	t.byTag = byTag
	t.lastRefresh = time.Now()

	t.logger.Info().
		Int("pages", len(byPath)).
		Int("tags", len(byTag)).
		Msg("tree cache refreshed")

	return nil
}

// buildTree recursively builds the navigation tree
func (t *TreeCache) buildTree(ctx context.Context, dirPath string, parent *NavNode) (*NavNode, error) {
	files, err := t.client.ListDir(ctx, t.publicLink, dirPath)
	if err != nil {
		return nil, err
	}

	// Create node for this directory
	node := &NavNode{
		Path:     "/" + strings.TrimPrefix(dirPath, "/"),
		FilePath: dirPath,
		Name:     path.Base(dirPath),
		IsDir:    true,
		Parent:   parent,
	}

	if dirPath == "" {
		node.Path = "/"
		node.Name = "root"
	}

	// Sort files: directories first, then by name
	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDir != files[j].IsDir {
			return files[i].IsDir
		}
		return files[i].Name < files[j].Name
	})

	for _, file := range files {
		filePath := path.Join(dirPath, file.Name)

		if file.IsDir {
			// Recursively process subdirectory
			child, err := t.buildTree(ctx, filePath, node)
			if err != nil {
				t.logger.Warn().Err(err).Str("path", filePath).Msg("failed to process directory")
				continue
			}
			// Only add directories that have content
			if len(child.Children) > 0 || child.HasIndex {
				node.Children = append(node.Children, child)
			}
		} else if strings.HasSuffix(file.Name, ".md") {
			// Markdown file
			name := strings.TrimSuffix(file.Name, ".md")
			urlPath := "/" + strings.TrimPrefix(path.Join(dirPath, name), "/")

			if name == "index" {
				// index.md belongs to parent directory
				node.HasIndex = true
				// Use directory name as title (capitalized)
				if node.Name != "root" && node.Name != "" {
					node.Title = strings.Title(node.Name)
				} else {
					node.Title = "Start"
				}
				node.ETag = file.ETag
				continue
			}

			child := &NavNode{
				Path:     urlPath,
				FilePath: filePath,
				Name:     name,
				Title:    name, // Default to filename, update from frontmatter later
				IsDir:    false,
				Parent:   node,
				ETag:     file.ETag,
			}
			node.Children = append(node.Children, child)
		}
	}

	return node, nil
}

// indexNode recursively indexes nodes by path and tag
func (t *TreeCache) indexNode(node *NavNode, byPath map[string]*NavNode, byTag map[string][]*NavNode) {
	byPath[node.Path] = node

	for _, tag := range node.Tags {
		byTag[tag] = append(byTag[tag], node)
	}

	for _, child := range node.Children {
		t.indexNode(child, byPath, byTag)
	}
}

// GetByPath returns a node by its URL path
func (t *TreeCache) GetByPath(urlPath string) *NavNode {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byPath[urlPath]
}

// GetByTag returns all nodes with a specific tag
func (t *TreeCache) GetByTag(tag string) []*NavNode {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.byTag[tag]
}

// GetChildren returns child nodes for a path
func (t *TreeCache) GetChildren(urlPath string) []*NavNode {
	t.mu.RLock()
	defer t.mu.RUnlock()

	node := t.byPath[urlPath]
	if node == nil {
		return nil
	}
	return node.Children
}

// LastRefresh returns when the tree was last refreshed
func (t *TreeCache) LastRefresh() time.Time {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.lastRefresh
}

// InvalidateAll forces a refresh on next access
func (t *TreeCache) InvalidateAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.lastRefresh = time.Time{}
}
