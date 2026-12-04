package isolation

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Mount shares a macOS folder with an isolated machine.
type Mount struct {
	Source string
	Dest   string
}

func (m Mount) String() string { return m.Source + ":" + m.Dest }

// Mounts returns the folders to share: the workspace at its own path, then
// specs, which are SOURCE[:DEST]. Sources have their symlinks resolved.
func Mounts(workspace string, specs []string, home string) ([]Mount, error) {
	if strings.ContainsAny(workspace, ",:") {
		return nil, fmt.Errorf("%s can't be shared with an isolated machine: its path contains a comma or colon", workspace)
	}
	out := []Mount{{Source: workspace, Dest: workspace}}
	for _, spec := range specs {
		src, dest, hasDest := strings.Cut(spec, ":")
		if src == "~" || strings.HasPrefix(src, "~/") {
			src = home + strings.TrimPrefix(src, "~")
		}
		if !hasDest {
			dest = src
		}
		if strings.ContainsAny(src+dest, ",:") {
			return nil, fmt.Errorf("mount %q: paths can't contain a comma or colon", spec)
		}
		if !filepath.IsAbs(src) || !filepath.IsAbs(dest) || filepath.Clean(dest) == "/" {
			return nil, fmt.Errorf("mount %q: use SOURCE[:DEST] with absolute paths (SOURCE can start with ~/)", spec)
		}
		real, err := filepath.EvalSymlinks(src)
		if err != nil {
			return nil, fmt.Errorf("mount %q: %w", spec, err)
		}
		if strings.ContainsAny(real, ",:") {
			return nil, fmt.Errorf("mount %q: paths can't contain a comma or colon", spec)
		}
		if info, err := os.Stat(real); err != nil {
			return nil, fmt.Errorf("mount %q: %w", spec, err)
		} else if !info.IsDir() {
			return nil, fmt.Errorf("mount %q: not a folder", spec)
		}
		out = append(out, Mount{Source: real, Dest: filepath.Clean(dest)})
	}
	return out, nil
}

// same reports whether two paths are one folder. Comparing inodes rather than
// text handles macOS's case-insensitive file names.
func same(a, b string) bool {
	ai, err := os.Stat(a)
	if err != nil {
		return false
	}
	bi, err := os.Stat(b)
	return err == nil && os.SameFile(ai, bi)
}

// inside reports whether child is strictly below parent.
func inside(child, parent string) bool {
	pi, err := os.Stat(parent)
	if err != nil {
		return false
	}
	for p := filepath.Clean(child); p != filepath.Dir(p); {
		p = filepath.Dir(p)
		if info, err := os.Stat(p); err == nil && os.SameFile(info, pi) {
			return true
		}
	}
	return false
}

func nested(a, b string) bool { return inside(a, b) || inside(b, a) }

// CheckFolders rejects shared folders a machine could use to reach more of
// macOS. A machine that can write to a folder's parent can replace the folder
// with a symlink to anywhere, which the next start would then share.
func CheckFolders(root, workspace string, mounts []Mount, s Store) error {
	for _, m := range mounts {
		if same(m.Source, root) || nested(m.Source, root) {
			return fmt.Errorf("%s can't be shared with an isolated machine: it overlaps %s, where devcontainer-orbstack keeps its state", m.Source, root)
		}
	}
	for i, a := range mounts {
		for _, b := range mounts[i+1:] {
			if same(a.Source, b.Source) || nested(a.Source, b.Source) {
				return fmt.Errorf("mount %s overlaps %s; shared folders can't be nested", b.Source, a.Source)
			}
		}
	}
	for other, e := range s.others(workspace) {
		for _, f := range e.Folders {
			if inside(workspace, f) {
				return insideError(workspace, other)
			}
			for _, m := range mounts {
				if nested(m.Source, f) {
					return fmt.Errorf("%s overlaps %s, which isolated workspace %s shares; shared folders can't be nested", m.Source, f, other)
				}
			}
		}
	}
	return nil
}

// CheckNormal rejects a normal machine for a folder that an isolated machine
// can write to, since the machine could have put a config there.
func CheckNormal(workspace string, s Store) error {
	for other, e := range s.others(workspace) {
		for _, f := range e.Folders {
			if same(workspace, f) || inside(workspace, f) {
				return insideError(workspace, other)
			}
		}
	}
	return nil
}

func insideError(workspace, other string) error {
	return fmt.Errorf("%s is shared with the isolated machine for %s, so it can't have its own machine; use `devcontainer-orbstack exec --workspace %s`", workspace, other, other)
}

// others returns the isolated workspaces besides this one that still exist.
func (s Store) others(workspace string) Store {
	out := Store{}
	for path, e := range s {
		if path == workspace || !e.Isolated {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			out[path] = e
		}
	}
	return out
}

// MissingGitDir returns the git directory a worktree or submodule needs when
// it's outside the shared folders, or "" if git will work.
func MissingGitDir(workspace string, mounts []Mount) string {
	raw, err := os.ReadFile(filepath.Join(workspace, ".git"))
	if err != nil {
		return "" // a normal checkout, or not a git repo
	}
	dir, ok := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir: ")
	if !ok {
		return ""
	}
	dir = absFrom(workspace, dir)
	if common, err := os.ReadFile(filepath.Join(dir, "commondir")); err == nil {
		dir = absFrom(dir, strings.TrimSpace(string(common)))
	}
	// .git is writable from the machine, so only name real git directories.
	for _, f := range []string{"HEAD", "objects", "refs"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return ""
		}
	}
	for _, m := range mounts {
		if same(dir, m.Source) || inside(dir, m.Source) {
			return ""
		}
	}
	return dir
}

func absFrom(base, p string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(base, p)
}
