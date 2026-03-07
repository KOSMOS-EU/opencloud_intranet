package render

import (
	"context"
	"sort"

	"github.com/nuTechnologies/opencloud_httpd/pkg/render/tags"
	"github.com/nuTechnologies/opencloud_httpd/pkg/webdav"
)

// TreeAdapter adapts webdav.TreeCache to tags.TreeProvider
type TreeAdapter struct {
	cache *webdav.TreeCache
}

// NewTreeAdapter creates a new tree adapter
func NewTreeAdapter(cache *webdav.TreeCache) *TreeAdapter {
	return &TreeAdapter{cache: cache}
}

// DirectoryAdapter provides file listing from WebDAV
type DirectoryAdapter struct {
	client     *webdav.Client
	publicLink string
}

// NewDirectoryAdapter creates a new directory adapter
func NewDirectoryAdapter(client *webdav.Client, publicLink string) *DirectoryAdapter {
	return &DirectoryAdapter{
		client:     client,
		publicLink: publicLink,
	}
}

// ListFiles returns files in a WebDAV directory
func (a *DirectoryAdapter) ListFiles(dirPath string) ([]tags.FileEntry, error) {
	files, err := a.client.ListDir(context.Background(), a.publicLink, dirPath)
	if err != nil {
		return nil, err
	}

	result := make([]tags.FileEntry, 0, len(files))
	for _, f := range files {
		// Create download path via /_media/
		downloadPath := "/_media/" + dirPath + "/" + f.Name

		result = append(result, tags.FileEntry{
			Name:  f.Name,
			Path:  downloadPath,
			Size:  f.Size,
			IsDir: f.IsDir,
		})
	}

	// Sort: directories first, then by name
	sort.Slice(result, func(i, j int) bool {
		if result[i].IsDir != result[j].IsDir {
			return result[i].IsDir
		}
		return result[i].Name < result[j].Name
	})

	return result, nil
}

// GetChildren returns child nodes for a path
func (a *TreeAdapter) GetChildren(urlPath string) []tags.NavNode {
	children := a.cache.GetChildren(urlPath)
	result := make([]tags.NavNode, len(children))
	for i, c := range children {
		result[i] = tags.NavNode{
			Path:        c.Path,
			Title:       c.Title,
			Description: c.Description,
			IsDir:       c.IsDir,
			HasIndex:    c.HasIndex,
		}
	}
	return result
}

// GetByTag returns all nodes with a specific tag
func (a *TreeAdapter) GetByTag(tag string) []tags.NavNode {
	nodes := a.cache.GetByTag(tag)
	result := make([]tags.NavNode, len(nodes))
	for i, n := range nodes {
		result[i] = tags.NavNode{
			Path:        n.Path,
			Title:       n.Title,
			Description: n.Description,
			IsDir:       n.IsDir,
			HasIndex:    n.HasIndex,
		}
	}
	return result
}

// GetByPath returns a node by its URL path
func (a *TreeAdapter) GetByPath(urlPath string) *tags.NavNode {
	n := a.cache.GetByPath(urlPath)
	if n == nil {
		return nil
	}
	return &tags.NavNode{
		Path:        n.Path,
		Title:       n.Title,
		Description: n.Description,
		IsDir:       n.IsDir,
		HasIndex:    n.HasIndex,
	}
}
