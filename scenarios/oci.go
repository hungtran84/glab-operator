package scenarios

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/content"
	"oras.land/oras-go/v2/registry/remote"
)

const maxScenarioFileSize = 8 << 20

// pullOCI downloads the scenario artifact ref (for example
// ghcr.io/hungtran84/kubelab-scenarios:v1.0.0) into cacheDir and returns the
// directory that holds the scenario directories and the resolved digest.
// Pulls are anonymous, which works for public artifacts.
func pullOCI(ref, cacheDir string) (string, string, error) {
	ref = strings.TrimPrefix(strings.TrimPrefix(ref, "oci://"), "https://")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	repo, err := remote.NewRepository(ref)
	if err != nil {
		return "", "", fmt.Errorf("oci ref %q: %w", ref, err)
	}
	tag := repo.Reference.Reference
	if tag == "" {
		return "", "", fmt.Errorf("oci ref %q has no tag or digest", ref)
	}
	desc, err := repo.Resolve(ctx, tag)
	if err != nil {
		return "", "", fmt.Errorf("resolve %s: %w", ref, err)
	}
	layers, err := layerDescriptors(ctx, repo, desc)
	if err != nil {
		return "", "", fmt.Errorf("read manifest %s: %w", ref, err)
	}

	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", "", err
	}
	work, err := os.MkdirTemp(cacheDir, "pull-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(work)
	out := filepath.Join(work, "content")
	if err := os.MkdirAll(out, 0o755); err != nil {
		return "", "", err
	}
	for _, l := range layers {
		rc, err := repo.Fetch(ctx, l)
		if err != nil {
			return "", "", fmt.Errorf("fetch layer %s: %w", l.Digest, err)
		}
		err = writeLayer(out, l, rc)
		rc.Close()
		if err != nil {
			return "", "", err
		}
	}

	final := filepath.Join(cacheDir, "oci")
	if err := os.RemoveAll(final); err != nil {
		return "", "", err
	}
	if err := os.Rename(out, final); err != nil {
		return "", "", err
	}
	root := final
	// If the artifact was packed from a parent directory, descend one level.
	if ids, _ := discover(os.DirFS(root)); len(ids) == 0 {
		if entries, err := os.ReadDir(root); err == nil && len(entries) == 1 && entries[0].IsDir() {
			root = filepath.Join(root, entries[0].Name())
		}
	}
	return root, desc.Digest.String(), nil
}

// layerDescriptors returns the layers of a manifest, following an index to
// its first manifest.
func layerDescriptors(ctx context.Context, repo *remote.Repository, desc ocispec.Descriptor) ([]ocispec.Descriptor, error) {
	raw, err := content.FetchAll(ctx, repo, desc)
	if err != nil {
		return nil, err
	}
	if desc.MediaType == ocispec.MediaTypeImageIndex {
		var idx ocispec.Index
		if err := json.Unmarshal(raw, &idx); err != nil {
			return nil, err
		}
		if len(idx.Manifests) == 0 {
			return nil, fmt.Errorf("empty index")
		}
		return layerDescriptors(ctx, repo, idx.Manifests[0])
	}
	var m ocispec.Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m.Layers, nil
}

func safeJoin(root, name string) (string, error) {
	clean := filepath.Clean(filepath.Join(root, name))
	if clean != root && !strings.HasPrefix(clean, root+string(os.PathSeparator)) {
		return "", fmt.Errorf("unsafe path %q in artifact", name)
	}
	return clean, nil
}

// writeLayer stores one layer. Tar layers (as pushed by "oras push" of a
// directory) are extracted; a plain file layer is written under its title.
func writeLayer(root string, l ocispec.Descriptor, r io.Reader) error {
	if strings.Contains(l.MediaType, "layer.v1.tar") || l.Annotations["io.deis.oras.content.unpack"] == "true" {
		if strings.HasSuffix(l.MediaType, "zstd") {
			return fmt.Errorf("zstd layers are not supported")
		}
		// oras pushes directories as gzip-compressed tar layers even when the
		// media type says plain tar, so detect gzip by its magic bytes.
		br := bufio.NewReader(r)
		var tr io.Reader = br
		if magic, _ := br.Peek(2); len(magic) == 2 && magic[0] == 0x1f && magic[1] == 0x8b {
			gz, err := gzip.NewReader(br)
			if err != nil {
				return err
			}
			defer gz.Close()
			tr = gz
		}
		// Directory entries in the tar already carry their path from the
		// pushed directory, so extract at the root.
		return extractTar(root, tar.NewReader(tr))
	}
	title := l.Annotations[ocispec.AnnotationTitle]
	if title == "" {
		return fmt.Errorf("layer %s (%s) has no file name", l.Digest, l.MediaType)
	}
	dst, err := safeJoin(root, title)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, io.LimitReader(r, maxScenarioFileSize))
	return err
}

func extractTar(root string, tr *tar.Reader) error {
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		dst, err := safeJoin(root, h.Name)
		if err != nil {
			return err
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, io.LimitReader(tr, maxScenarioFileSize))
			f.Close()
			if err != nil {
				return err
			}
		}
	}
}
