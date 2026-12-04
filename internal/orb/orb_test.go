package orb

import (
	"strings"
	"testing"
)

func TestCreateArgs(t *testing.T) {
	normal := CreateArgs("m", CreateOptions{Distro: "ubuntu:noble", Memory: "4G"})
	if got := strings.Join(normal, " "); got != "create --memory 4G ubuntu:noble m" {
		t.Errorf("normal = %q", got)
	}
	isolated := CreateArgs("m", CreateOptions{Distro: "ubuntu", Isolation: &Isolation{
		Mounts: []string{"/a:/a", "/b:/c"}, BlockNetwork: true, ForwardSSHAgent: true,
	}})
	want := "create --isolated --isolate-network --forward-ssh-agent --mount /a:/a --mount /b:/c ubuntu m"
	if got := strings.Join(isolated, " "); got != want {
		t.Errorf("isolated = %q, want %q", got, want)
	}
	open := CreateArgs("m", CreateOptions{Distro: "ubuntu", Isolation: &Isolation{}})
	if got := strings.Join(open, " "); got != "create --isolated ubuntu m" {
		t.Errorf("network and agent flags should be opt-in here: %q", got)
	}
}
