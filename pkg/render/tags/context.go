package tags

// TreeProvider provides access to the navigation tree
type TreeProvider interface {
	// GetChildren returns child nodes for a path
	GetChildren(urlPath string) []NavNode
	// GetByTag returns all nodes with a specific tag
	GetByTag(tag string) []NavNode
	// GetByPath returns a node by its URL path
	GetByPath(urlPath string) *NavNode
}

// DirectoryLister lists actual files in a WebDAV directory
type DirectoryLister interface {
	// ListFiles returns files in a directory path
	ListFiles(dirPath string) ([]FileEntry, error)
}

// NavNode represents a page in the navigation tree (mirrors webdav.NavNode)
type NavNode struct {
	Path        string
	Title       string
	Description string
	IsDir       bool
	HasIndex    bool
}

// FileEntry represents a file in a directory listing
type FileEntry struct {
	Name     string // Filename
	Path     string // Full path for download link
	Size     int64  // File size in bytes
	IsDir    bool   // Is directory?
	MimeType string // MIME type (optional)
}

// RenderContext provides context for tag rendering
type RenderContext struct {
	CurrentPath string
	Tree        TreeProvider
	DirLister   DirectoryLister
}
