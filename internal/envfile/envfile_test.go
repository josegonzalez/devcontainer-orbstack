package envfile

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/josegonzalez/devcontainer-orbstack/internal/config"
	"github.com/josegonzalez/devcontainer-orbstack/internal/state"
)

func TestQuote(t *testing.T) {
	cases := map[string]string{
		`plain`:                            `"plain"`,
		`a "b" $c ` + "`d`" + ` \e`:        `"a \"b\" \$c \` + "`d\\`" + ` \\e"`,
		`/x:${containerEnv:PATH}`:          `"/x:${PATH}"`,
		`/usr/local/share/nvm/bin:${PATH}`: `"/usr/local/share/nvm/bin:${PATH}"`,
		`$HOME stays literal`:              `"\$HOME stays literal"`,
		`${not valid}`:                     `"\${not valid}"`,
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestRenderEvaluatesInBash(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not available")
	}
	out, err := Render(Input{
		FeatureEnv: []state.FeatureEnv{{ID: "node", Env: config.OrderedEnv{{Key: "PATH", Value: "/nvm/bin:${PATH}"}}}},
		ContainerEnv: config.OrderedEnv{
			{Key: "GOROOT", Value: "/usr/local/go"},
			{Key: "WEIRD", Value: `it's "$quoted" ` + "`x`"},
		},
		Machine:   "dco-x-123456",
		HostHome:  "/Users/me",
		RemoteEnv: config.OrderedEnv{{Key: "PATH", Value: "/usr/local/go/bin:${containerEnv:PATH}"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "-c", out+`printf '%s\n' "$PATH" "$WEIRD" "$DCO_MACHINE" "$DCO_HOST_HOME"`)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("bash: %v\n%s", err, out)
	}
	want := "/usr/local/go/bin:/nvm/bin:/usr/bin:/bin\n" + `it's "$quoted" ` + "`x`\n" + "dco-x-123456\n/Users/me\n"
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s\nscript:\n%s", got, want, out)
	}
}

func TestRenderRejectsBadNames(t *testing.T) {
	_, err := Render(Input{ContainerEnv: config.OrderedEnv{{Key: "BAD-NAME", Value: "x"}}})
	if err == nil || !strings.Contains(err.Error(), "BAD-NAME") {
		t.Errorf("err = %v", err)
	}
}

func TestPathDirs(t *testing.T) {
	got := PathDirs(config.OrderedEnv{{Key: "PATH", Value: "/nvm/current/bin:${PATH}:/extra"}}, nil)
	if strings.Join(got, ",") != "/nvm/current/bin,/extra" {
		t.Errorf("PathDirs = %v", got)
	}
}
