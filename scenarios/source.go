package scenarios

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strings"
)

// Source describes where lab scenarios are loaded from.
//
// Supported today:
//   - embedded (default): scenarios compiled into the binary.
//   - dir: a directory on disk, for example a mounted ConfigMap or a cache
//     directory filled by another process.
//
// Planned, not implemented yet (selecting them fails fast at startup):
//   - oci: an OCI artifact such as ghcr.io/hungtran84/kubelab-scenarios:<tag>,
//     pulled with oras-go into the cache directory.
//   - git: a repository and ref cloned with go-git into the cache directory,
//     refreshed periodically.
//
// Every source exposes the same layout: <scenario-id>/scenario.yaml plus
// setup.yaml, instructions.md and verify.sh.
type Source struct {
	Type string
	FS   fs.FS
	IDs  []string
}

// Load reads SCENARIO_SOURCE (embedded|dir|oci|git), SCENARIO_DIR and
// SCENARIO_CACHE_DIR from the environment.
func Load() (*Source, error) {
	t := strings.ToLower(strings.TrimSpace(os.Getenv("SCENARIO_SOURCE")))
	switch t {
	case "", "embedded":
		return &Source{Type: "embedded", FS: FS, IDs: ListIDs}, nil
	case "dir", "configmap":
		dir := os.Getenv("SCENARIO_DIR")
		if dir == "" {
			return nil, fmt.Errorf("SCENARIO_DIR is required when SCENARIO_SOURCE=%s", t)
		}
		fsys := os.DirFS(dir)
		ids, err := discover(fsys)
		if err != nil {
			return nil, fmt.Errorf("scenario dir %s: %w", dir, err)
		}
		if len(ids) == 0 {
			return nil, fmt.Errorf("scenario dir %s contains no scenario.yaml", dir)
		}
		return &Source{Type: "dir", FS: fsys, IDs: ids}, nil
	case "oci", "git":
		// TODO(scenarios): implement oci (oras-go) and git (go-git) sources that
		// download into SCENARIO_CACHE_DIR (an emptyDir) and then serve it like dir.
		return nil, fmt.Errorf("SCENARIO_SOURCE=%s is not implemented yet; use embedded or dir", t)
	default:
		return nil, fmt.Errorf("unknown SCENARIO_SOURCE %q", t)
	}
}

// discover lists directories that contain a scenario.yaml, keeping the
// embedded catalog order first and appending any extra scenarios sorted.
func discover(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	found := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := fs.Stat(fsys, path.Join(e.Name(), "scenario.yaml")); err == nil {
			found[e.Name()] = true
		}
	}
	var ids []string
	for _, id := range ListIDs {
		if found[id] {
			ids = append(ids, id)
			delete(found, id)
		}
	}
	var extra []string
	for id := range found {
		extra = append(extra, id)
	}
	sort.Strings(extra)
	return append(ids, extra...), nil
}

// Active is the scenario source used by the process. It defaults to the
// embedded scenarios until SetSource is called from main.
var Active = &Source{Type: "embedded", FS: FS, IDs: ListIDs}

// SetSource installs the scenario source.
func SetSource(s *Source) { Active = s }

// ReadFile reads a file from the active scenario source.
func ReadFile(name string) ([]byte, error) { return fs.ReadFile(Active.FS, name) }
