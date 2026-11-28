package service

import (
	"io/fs"
	"net/http"
	"strings"

	"maccms-go/resource"
)

// EmbeddedFileServer serves static files directly from the embedded filesystem
type EmbeddedFileServer struct {
	handler http.Handler
}

// NewEmbeddedFileServer creates a new server that serves from embedded resources
func NewEmbeddedFileServer() *EmbeddedFileServer {
	// Create a sub filesystem rooted at "public" for static files
	publicFS, err := fs.Sub(resource.Files, "public")
	if err != nil {
		// Fallback to root filesystem
		return &EmbeddedFileServer{
			handler: http.FileServer(http.FS(resource.Files)),
		}
	}
	return &EmbeddedFileServer{
		handler: http.FileServer(http.FS(publicFS)),
	}
}

// ServeHTTP implements http.Handler
func (s *EmbeddedFileServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Remove leading slash and normalize path
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}

	// Try to serve the file
	s.handler.ServeHTTP(w, r)
}

// GetEmbeddedTemplateContent reads a file from the embedded filesystem.
// Templates live under resource/template/, while static assets live under
// resource/public/. Callers may pass either a resource-relative path or a
// bare template path.
func GetEmbeddedTemplateContent(path string) ([]byte, error) {
	path = strings.TrimPrefix(strings.TrimSpace(path), "/")
	path = strings.TrimPrefix(path, "resource/")
	if strings.HasPrefix(path, "template/") || strings.HasPrefix(path, "public/") {
		return resource.Files.ReadFile(path)
	}
	return resource.Files.ReadFile("template/" + path)
}

// GetEmbeddedSQLContent reads the single embedded install SQL file.
func GetEmbeddedSQLContent(filename string) ([]byte, error) {
	if filename == "" || filename == "install.sql" {
		return resource.Files.ReadFile("sql/install.sql")
	}
	return resource.Files.ReadFile("sql/" + filename)
}

// EmbeddedFS returns the embedded filesystem for use with GoFrame
func EmbeddedFS() fs.FS {
	return resource.Files
}

// GetTemplateFS returns a filesystem rooted at "template" for GoFrame view engine
func GetTemplateFS() fs.FS {
	subFS, err := fs.Sub(resource.Files, "template")
	if err != nil {
		return resource.Files
	}
	return subFS
}

// GetPublicFS returns a filesystem rooted at "public" for static files
func GetPublicFS() fs.FS {
	subFS, err := fs.Sub(resource.Files, "public")
	if err != nil {
		return resource.Files
	}
	return subFS
}
