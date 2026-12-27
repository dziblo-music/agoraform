package asset

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/dziblo-music/agoraform/internal/resource"
)

// Bind resolves source.file attributes onto resources in place.
//
// origin is the manifest path used in diagnostics. baseDir is the manifest
// directory. configuredRoot is the optional assets.root value. Missing,
// unreadable, directory, traversal, and symlink-escape paths fail before
// providers run.
func Bind(origin, baseDir, configuredRoot string, resources []resource.Resource) error {
	if origin == "" {
		origin = "manifest"
	}
	needRoot := false
	for _, res := range resources {
		_, present, err := SourceFile(res.Attributes)
		if err != nil {
			return fmt.Errorf("%s: resource %s: %w", origin, res.Address, err)
		}
		if present {
			needRoot = true
			break
		}
	}
	if strings.TrimSpace(configuredRoot) != "" && strings.TrimSpace(baseDir) != "" {
		needRoot = true
	}
	if !needRoot {
		return nil
	}

	root, err := NewRoot(baseDir, configuredRoot)
	if err != nil {
		return fmt.Errorf("%s: %w", origin, err)
	}

	for i := range resources {
		file, present, err := SourceFile(resources[i].Attributes)
		if err != nil {
			return fmt.Errorf("%s: resource %s: %w", origin, resources[i].Address, err)
		}
		if !present {
			continue
		}
		asset, err := root.Resolve(file)
		if err != nil {
			return fmt.Errorf("%s: resource %s: attribute %s.%s: %w", origin, resources[i].Address, AttrName, AttrFile, err)
		}
		resources[i].LocalAsset = &asset
	}
	return nil
}

// Resolve fingerprints a file declared relative to the asset root.
func (r Root) Resolve(file string) (resource.LocalAsset, error) {
	rootInfo, err := os.Stat(r.dir)
	if err != nil {
		return resource.LocalAsset{}, fmt.Errorf("cannot access asset root")
	}
	display, f, info, err := r.openRegular(file, rootInfo)
	if err != nil {
		return resource.LocalAsset{}, err
	}
	defer f.Close()
	digest, mediaType, err := fingerprint(f, display)
	if err != nil {
		return resource.LocalAsset{}, err
	}

	return resource.NewLocalAsset(display, digest, info.Size(), mediaType, func() (io.ReadCloser, error) {
		_, src, current, err := r.openRegular(display, rootInfo)
		if err != nil {
			return nil, err
		}
		defer src.Close()
		if current.Size() != info.Size() {
			return nil, fmt.Errorf("asset %q changed since planning", display)
		}
		return verifiedCopy(src, display, digest, info.Size())
	}), nil
}

// Verify the same bytes the provider will consume, even if the original
// changes during upload. Keep memory bounded for large videos.
func verifiedCopy(src io.Reader, display, digest string, size int64) (io.ReadCloser, error) {
	f, err := os.CreateTemp("", "agoraform-asset-*")
	if err != nil {
		return nil, fmt.Errorf("cannot stage asset %q", display)
	}
	copyFile := &snapshot{File: f}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(src, size+1))
	if err != nil || n != size || hex.EncodeToString(h.Sum(nil)) != digest {
		copyFile.Close()
		return nil, fmt.Errorf("cannot verify asset %q against planned digest", display)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		copyFile.Close()
		return nil, fmt.Errorf("cannot rewind asset %q", display)
	}
	return copyFile, nil
}

type snapshot struct{ *os.File }

func (s *snapshot) Close() error {
	err := s.File.Close()
	removeErr := os.Remove(s.Name())
	if err != nil || removeErr != nil {
		return fmt.Errorf("cannot clean up temporary asset")
	}
	return nil
}

func (r Root) openRegular(file string, expected os.FileInfo) (string, *os.File, os.FileInfo, error) {
	display, rel, err := r.safeFile(file)
	if err != nil {
		return "", nil, nil, err
	}
	root, err := os.OpenRoot(r.dir)
	if err != nil {
		return "", nil, nil, fmt.Errorf("cannot open asset root")
	}
	defer root.Close()
	actual, err := root.Stat(".")
	if err != nil || !os.SameFile(expected, actual) {
		return "", nil, nil, fmt.Errorf("asset root changed")
	}
	info, err := root.Stat(rel)
	if err != nil {
		return "", nil, nil, accessError(display, err)
	}
	if info.IsDir() {
		return "", nil, nil, fmt.Errorf("%q is a directory, not a file", display)
	}
	if !info.Mode().IsRegular() {
		return "", nil, nil, fmt.Errorf("%q is not a regular file", display)
	}
	f, err := root.OpenFile(rel, os.O_RDONLY|nonblock, 0)
	if err != nil {
		return "", nil, nil, accessError(display, err)
	}
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		f.Close()
		return "", nil, nil, fmt.Errorf("asset %q changed while opening", display)
	}
	return display, f, opened, nil
}

func (r Root) safeFile(file string) (display, relative string, err error) {
	raw := strings.TrimSpace(file)
	if raw == "" {
		return "", "", fmt.Errorf("file path is empty")
	}
	if isForbiddenAbsolute(raw) {
		return "", "", fmt.Errorf("file path must be relative to the asset root; absolute paths are not portable")
	}

	display = slashPath(raw)
	if display == "." {
		return "", "", fmt.Errorf("%q is a directory, not a file", display)
	}
	if escapesParent(display) {
		return "", "", fmt.Errorf("file %q escapes the asset root", display)
	}

	abs := filepath.Join(r.dir, filepath.FromSlash(display))
	resolvedRoot, err := evalExisting(r.dir)
	if err != nil {
		return "", "", fmt.Errorf("cannot resolve asset root")
	}
	resolvedFile, err := evalExisting(abs)
	if err != nil {
		return "", "", accessError(display, err)
	}
	rel, err := filepath.Rel(resolvedRoot, resolvedFile)
	if err != nil || escapesParent(rel) {
		return "", "", fmt.Errorf("file %q escapes the asset root", display)
	}
	return display, rel, nil
}

func fingerprint(r io.Reader, display string) (digest, mediaType string, err error) {
	h := sha256.New()
	head := make([]byte, 512)
	n, readErr := io.ReadFull(r, head)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return "", "", fmt.Errorf("cannot read file %q", display)
	}
	head = head[:n]
	if _, err := h.Write(head); err != nil {
		return "", "", fmt.Errorf("cannot fingerprint file %q", display)
	}
	if _, err := io.Copy(h, r); err != nil {
		return "", "", fmt.Errorf("cannot fingerprint file %q", display)
	}
	return hex.EncodeToString(h.Sum(nil)), detectMediaType(display, head), nil
}

func detectMediaType(display string, head []byte) string {
	detected := http.DetectContentType(head)
	if detected != "application/octet-stream" {
		return detected
	}
	if ext := strings.ToLower(filepath.Ext(display)); ext != "" {
		if t := mime.TypeByExtension(ext); t != "" {
			return t
		}
	}
	return detected
}

func evalExisting(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

func containPath(root, target string) error {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return err
	}
	if escapesParent(rel) {
		return fmt.Errorf("escapes root")
	}
	return nil
}

func accessError(display string, err error) error {
	if err == nil {
		return fmt.Errorf("cannot access file %q", display)
	}
	if os.IsNotExist(err) {
		return fmt.Errorf("file not found: %s", display)
	}
	if os.IsPermission(err) {
		return fmt.Errorf("file is unreadable: %s", display)
	}
	return fmt.Errorf("cannot access file %q", display)
}
