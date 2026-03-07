package webdav

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

// Client provides WebDAV access to OpenCloud public links
type Client struct {
	baseURL    string // e.g., "https://cloud.brandis.eu"
	httpClient *http.Client
	logger     zerolog.Logger
}

// FileInfo represents a file or directory in WebDAV
type FileInfo struct {
	Path        string
	Name        string
	IsDir       bool
	Size        int64
	ContentType string
	ETag        string
	ModTime     time.Time
}

// NewClient creates a new WebDAV client
func NewClient(baseURL string, logger zerolog.Logger) *Client {
	return &Client{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		logger: logger,
	}
}

// buildURL constructs the WebDAV URL for a public link
func (c *Client) buildURL(publicLink, filePath string) string {
	filePath = strings.TrimPrefix(filePath, "/")
	return fmt.Sprintf("%s/remote.php/dav/public-files/%s/%s", c.baseURL, publicLink, filePath)
}

// GetFile fetches file content with conditional GET (ETag support)
// Returns: content, newETag, wasModified, error
func (c *Client) GetFile(ctx context.Context, publicLink, filePath, etag string) ([]byte, string, bool, error) {
	url := c.buildURL(publicLink, filePath)

	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, "", false, err
	}

	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", false, err
	}
	defer resp.Body.Close()

	// Not modified
	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, false, nil
	}

	if resp.StatusCode != http.StatusOK {
		return nil, "", false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", false, err
	}

	newETag := resp.Header.Get("ETag")
	return content, newETag, true, nil
}

// ListDir returns the contents of a directory via PROPFIND
func (c *Client) ListDir(ctx context.Context, publicLink, dirPath string) ([]FileInfo, error) {
	url := c.buildURL(publicLink, dirPath)
	if !strings.HasSuffix(url, "/") {
		url += "/"
	}

	req, err := http.NewRequestWithContext(ctx, "PROPFIND", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("PROPFIND failed: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return parsePropfindResponse(body, dirPath)
}

// Stat returns file info for a single path
func (c *Client) Stat(ctx context.Context, publicLink, filePath string) (*FileInfo, error) {
	url := c.buildURL(publicLink, filePath)

	req, err := http.NewRequestWithContext(ctx, "PROPFIND", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Depth", "0")
	req.Header.Set("Content-Type", "application/xml")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("not found: %s", filePath)
	}

	if resp.StatusCode != http.StatusMultiStatus && resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("PROPFIND failed: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	files, err := parsePropfindResponse(body, filePath)
	if err != nil {
		return nil, err
	}

	if len(files) == 0 {
		return nil, fmt.Errorf("not found: %s", filePath)
	}

	return &files[0], nil
}

// XML structures for PROPFIND parsing
type multiStatus struct {
	XMLName   xml.Name   `xml:"multistatus"`
	Responses []response `xml:"response"`
}

type response struct {
	Href     string   `xml:"href"`
	Propstat propstat `xml:"propstat"`
}

type propstat struct {
	Prop   prop   `xml:"prop"`
	Status string `xml:"status"`
}

type prop struct {
	DisplayName  string       `xml:"displayname"`
	GetETag      string       `xml:"getetag"`
	ContentType  string       `xml:"getcontenttype"`
	ContentLen   int64        `xml:"getcontentlength"`
	LastModified string       `xml:"getlastmodified"`
	ResourceType resourceType `xml:"resourcetype"`
}

type resourceType struct {
	Collection *struct{} `xml:"collection"`
}

func parsePropfindResponse(data []byte, basePath string) ([]FileInfo, error) {
	var ms multiStatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("failed to parse PROPFIND response: %w", err)
	}

	var files []FileInfo
	for _, resp := range ms.Responses {
		// Extract filename from href
		href := resp.Href
		name := path.Base(strings.TrimSuffix(href, "/"))

		// Skip the directory itself (first entry usually)
		if name == path.Base(strings.TrimSuffix(basePath, "/")) && len(ms.Responses) > 1 {
			continue
		}

		// Skip hidden files/dirs
		if strings.HasPrefix(name, ".") {
			continue
		}

		isDir := resp.Propstat.Prop.ResourceType.Collection != nil

		// Parse modification time
		var modTime time.Time
		if resp.Propstat.Prop.LastModified != "" {
			modTime, _ = time.Parse(time.RFC1123, resp.Propstat.Prop.LastModified)
		}

		// Clean up ETag (remove quotes)
		etag := strings.Trim(resp.Propstat.Prop.GetETag, "\"")

		files = append(files, FileInfo{
			Path:        href,
			Name:        name,
			IsDir:       isDir,
			Size:        resp.Propstat.Prop.ContentLen,
			ContentType: resp.Propstat.Prop.ContentType,
			ETag:        etag,
			ModTime:     modTime,
		})
	}

	return files, nil
}
