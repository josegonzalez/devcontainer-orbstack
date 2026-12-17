// Package features downloads devcontainer features, orders them, and builds
// the environment their install scripts expect.
package features

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	"oras.land/oras-go/v2/registry/remote"
	"oras.land/oras-go/v2/registry/remote/auth"
	"oras.land/oras-go/v2/registry/remote/credentials"
	"oras.land/oras-go/v2/registry/remote/retry"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
)

// LayerMediaType is the media type of a feature's content layer.
const LayerMediaType = "application/vnd.devcontainers.layer.v1+tar"

// Option is one entry of a feature's options.
type Option struct {
	Type    string `json:"type"`
	Default any    `json:"default"`
}

// Metadata is the subset of devcontainer-feature.json the runner uses.
type Metadata struct {
	ID            string            `json:"id"`
	Version       string            `json:"version"`
	Options       map[string]Option `json:"options"`
	ContainerEnv  config.OrderedEnv `json:"containerEnv"`
	InstallsAfter []string          `json:"installsAfter"`
	DependsOn     map[string]any    `json:"dependsOn"`
}

// Resolved is a downloaded feature ready to install.
type Resolved struct {
	Ref      string
	Dir      string
	Metadata Metadata
	Options  map[string]any
}

// Fetcher downloads a feature reference into dir.
type Fetcher interface {
	Fetch(ctx context.Context, ref, dir string) error
}

// IsLocal reports whether a feature reference is a local path.
func IsLocal(ref string) bool {
	return strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "../")
}

// BaseRef strips the tag or digest from an OCI reference, so installsAfter
// entries match regardless of version.
func BaseRef(ref string) string {
	if i := strings.Index(ref, "@"); i >= 0 {
		return ref[:i]
	}
	slash := strings.LastIndex(ref, "/")
	if colon := strings.LastIndex(ref, ":"); colon > slash {
		return ref[:colon]
	}
	return ref
}

var nonWord = regexp.MustCompile(`[^A-Za-z0-9_]`)

// OptionEnvName converts an option id to its environment variable name, as
// the devcontainer spec does: non-word characters become "_", uppercased.
func OptionEnvName(id string) string {
	name := strings.ToUpper(nonWord.ReplaceAllString(id, "_"))
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name
}

// OptionEnv returns the option variables for a feature: defaults from the
// metadata, overridden by the user's options, sorted by name.
func OptionEnv(md Metadata, user map[string]any) []string {
	values := map[string]any{}
	for id, opt := range md.Options {
		if opt.Default != nil {
			values[id] = opt.Default
		}
	}
	for id, v := range user {
		values[id] = v
	}
	var out []string
	for id, v := range values {
		out = append(out, OptionEnvName(id)+"="+fmt.Sprint(v))
	}
	sort.Strings(out)
	return out
}

// Order returns features in install order: config order, except that a
// feature listed in another's installsAfter goes first.
func Order(fs []Resolved) ([]Resolved, error) {
	index := map[string]int{}
	for i, f := range fs {
		index[BaseRef(f.Ref)] = i
	}
	var out []Resolved
	state := make([]int, len(fs)) // 0 = new, 1 = visiting, 2 = done
	var visit func(i int) error
	visit = func(i int) error {
		switch state[i] {
		case 1:
			return fmt.Errorf("installsAfter cycle involving %s", fs[i].Ref)
		case 2:
			return nil
		}
		state[i] = 1
		for _, after := range fs[i].Metadata.InstallsAfter {
			if j, ok := index[BaseRef(after)]; ok && j != i {
				if err := visit(j); err != nil {
					return err
				}
			}
		}
		state[i] = 2
		out = append(out, fs[i])
		return nil
	}
	for i := range fs {
		if err := visit(i); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Resolve downloads every feature into featuresDir and reads its metadata.
// configDir is the directory of the devcontainer.json, which local feature
// paths are relative to.
func Resolve(ctx context.Context, fetcher Fetcher, featuresDir, configDir string, fs []config.Feature) ([]Resolved, []string, error) {
	if err := os.RemoveAll(featuresDir); err != nil {
		return nil, nil, err
	}
	var out []Resolved
	var warnings []string
	listed := map[string]bool{}
	for _, f := range fs {
		listed[BaseRef(f.ID)] = true
	}
	for i, f := range fs {
		dir := filepath.Join(featuresDir, fmt.Sprintf("%02d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, nil, err
		}
		switch {
		case IsLocal(f.ID):
			if err := copyDir(filepath.Join(configDir, f.ID), dir); err != nil {
				return nil, nil, fmt.Errorf("feature %s: %w", f.ID, err)
			}
		case strings.HasPrefix(f.ID, "http://") || strings.HasPrefix(f.ID, "https://"):
			return nil, nil, fmt.Errorf("feature %s: tarball URLs are not supported; use an OCI reference or a local path", f.ID)
		default:
			if err := fetcher.Fetch(ctx, f.ID, dir); err != nil {
				return nil, nil, fmt.Errorf("feature %s: %w", f.ID, err)
			}
		}
		raw, err := os.ReadFile(filepath.Join(dir, "devcontainer-feature.json"))
		if err != nil {
			return nil, nil, fmt.Errorf("feature %s: %w", f.ID, err)
		}
		var md Metadata
		if err := json.Unmarshal(raw, &md); err != nil {
			return nil, nil, fmt.Errorf("feature %s: devcontainer-feature.json: %w", f.ID, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "install.sh")); err != nil {
			return nil, nil, fmt.Errorf("feature %s: install.sh: %w", f.ID, err)
		}
		for dep := range md.DependsOn {
			if !listed[BaseRef(dep)] {
				warnings = append(warnings, fmt.Sprintf("feature %s depends on %s, which is not listed; add it to features", f.ID, dep))
			}
		}
		out = append(out, Resolved{Ref: f.ID, Dir: dir, Metadata: md, Options: f.Options})
	}
	ordered, err := Order(out)
	return ordered, warnings, err
}

// RemoteUser is the user the features are installed for.
type RemoteUser struct {
	Name string
	Home string
}

// EnvFile returns devcontainer-features.env for one feature: its options
// plus the _REMOTE_USER and _CONTAINER_USER variables.
func EnvFile(f Resolved, u RemoteUser) string {
	var b strings.Builder
	lines := OptionEnv(f.Metadata, f.Options)
	lines = append(lines,
		"_REMOTE_USER="+u.Name,
		"_REMOTE_USER_HOME="+u.Home,
		"_CONTAINER_USER="+u.Name,
		"_CONTAINER_USER_HOME="+u.Home,
	)
	for _, l := range lines {
		k, v, _ := strings.Cut(l, "=")
		fmt.Fprintf(&b, "%s=%s\n", k, shellQuote(v))
	}
	return b.String()
}

// InstallScript is the bash script that unpacks a feature from a tar on stdin
// and runs its install.sh as root.
const InstallScript = `set -e
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
chmod 755 "$dir"
tar -xf - -C "$dir"
cd "$dir"
set -a
. ./devcontainer-features.env
set +a
chmod +x ./install.sh
./install.sh </dev/null
`

// Tar writes the files in dir as a tar archive. Features are sent to the
// machine this way because an isolated machine can't see the cache directory.
func Tar(dir string, w io.Writer) error {
	tw := tar.NewWriter(w)
	if err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if rel == "." || (!d.IsDir() && !d.Type().IsRegular()) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr := &tar.Header{Name: filepath.ToSlash(rel), Mode: int64(info.Mode().Perm()), ModTime: info.ModTime()}
		if d.IsDir() {
			hdr.Typeflag = tar.TypeDir
			hdr.Name += "/"
			return tw.WriteHeader(hdr)
		}
		hdr.Typeflag = tar.TypeReg
		hdr.Size = info.Size()
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	}); err != nil {
		return err
	}
	return tw.Close()
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// OCIFetcher downloads features from OCI registries, using Docker's stored
// credentials when present.
type OCIFetcher struct{}

// Fetch downloads ref's content layer and unpacks it into dir.
func (OCIFetcher) Fetch(ctx context.Context, ref, dir string) error {
	repo, err := remote.NewRepository(ref)
	if err != nil {
		return err
	}
	client := &auth.Client{Client: retry.DefaultClient, Cache: auth.NewCache()}
	if store, err := credentials.NewStoreFromDocker(credentials.StoreOptions{}); err == nil {
		client.Credential = credentials.Credential(store)
	}
	repo.Client = client
	tag := repo.Reference.Reference
	if tag == "" {
		tag = "latest"
	}
	_, rc, err := repo.FetchReference(ctx, tag)
	if err != nil {
		return err
	}
	defer rc.Close()
	var manifest ocispec.Manifest
	if err := json.NewDecoder(io.LimitReader(rc, 4<<20)).Decode(&manifest); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	var layer *ocispec.Descriptor
	for i := range manifest.Layers {
		if manifest.Layers[i].MediaType == LayerMediaType {
			layer = &manifest.Layers[i]
			break
		}
	}
	if layer == nil && len(manifest.Layers) > 0 {
		layer = &manifest.Layers[0]
	}
	if layer == nil {
		return errors.New("manifest has no layers")
	}
	blob, err := repo.Fetch(ctx, *layer)
	if err != nil {
		return err
	}
	defer blob.Close()
	return Untar(blob, dir)
}

// Untar unpacks a tar or gzipped tar into dir, rejecting paths that escape it.
func Untar(r io.Reader, dir string) error {
	br := bufio.NewReader(r)
	if magic, err := br.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return err
		}
		defer gz.Close()
		return untar(gz, dir)
	}
	return untar(br, dir)
}

func untar(r io.Reader, dir string) error {
	tr := tar.NewReader(r)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(hdr.Name)
		if name == "." {
			continue
		}
		if filepath.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") {
			return fmt.Errorf("unsafe path in feature archive: %s", hdr.Name)
		}
		target := filepath.Join(dir, name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o777|0o600)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		}
	}
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, info.Mode().Perm()|0o600)
	})
}
