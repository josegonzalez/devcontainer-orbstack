package runner

import (
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
)

func TestHookArgv(t *testing.T) {
	if got := hookArgv(config.Command{Shell: "make deps && echo ok"}); strings.Join(got, "|") != "bash|-lc|make deps && echo ok" {
		t.Errorf("shell form = %q", got)
	}
	got := hookArgv(config.Command{Args: []string{"ln", "-sf", "a b", "c"}})
	want := []string{"bash", "-lc", `exec "$0" "$@"`, "ln", "-sf", "a b", "c"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("array form = %q, want %q", got, want)
	}
}
