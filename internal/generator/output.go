package generator

import (
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

func safePathElement(part string) bool {
	if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") {
		return false
	}
	for _, c := range part {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func validateModule(module string) error {
	for _, part := range strings.Split(module, "/") {
		if !safePathElement(part) {
			return fmt.Errorf("invalid Go module path %q: use nonempty path components containing letters, digits, dots, underscores or hyphens", module)
		}
	}
	return nil
}

// writeProject refuses to overwrite an existing project and confines writes to the destination
func writeProject(destination string, files map[string]string) error {
	if strings.TrimSpace(destination) == "" {
		return fmt.Errorf("output directory is required")
	}
	paths := make([]string, 0, len(files))
	for name := range files {
		if !filepath.IsLocal(filepath.FromSlash(name)) || path.Clean(name) != name || name == "." {
			return fmt.Errorf("invalid generated file path %q", name)
		}
		paths = append(paths, name)
	}
	sort.Strings(paths)
	for _, name := range paths {
		if path.Ext(name) != ".go" {
			continue
		}
		source, err := format.Source([]byte(files[name]))
		if err != nil {
			return fmt.Errorf("format %s: %w", name, err)
		}
		files[name] = string(source)
	}
	info, err := os.Lstat(destination)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("output %q must be a directory, not a file or symbolic link", destination)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect output: %w", err)
	}
	if err := os.MkdirAll(destination, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return fmt.Errorf("open output directory: %w", err)
	}
	defer root.Close()
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	entries, err := directory.ReadDir(-1)
	directory.Close()
	if err != nil {
		return fmt.Errorf("inspect output directory: %w", err)
	}
	if len(entries) != 0 {
		return fmt.Errorf("output directory %q is not empty; choose a new or empty directory", destination)
	}
	for _, path := range paths {
		if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("create directory for %s: %w", path, err)
		}
		file, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return fmt.Errorf("create %s: %w", path, err)
		}
		_, writeErr := file.WriteString(files[path])
		closeErr := file.Close()
		if writeErr != nil {
			return fmt.Errorf("write %s: %w", path, writeErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close %s: %w", path, closeErr)
		}
	}
	return nil
}
