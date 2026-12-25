package orb

import (
	"strings"
	"testing"
)

func TestParseVersion(t *testing.T) {
	v, err := ParseVersion("Version: 2.3.1 (2030100)\nCommit: 78c3420 (v2.3.1)\n")
	if err != nil || v != (Version{2, 3, 1}) {
		t.Fatalf("ParseVersion = %v, %v", v, err)
	}
	if v.Less(NetworkIsolationVersion) || !(Version{2, 2, 5}).Less(NetworkIsolationVersion) || !(Version{2, 2, 10}).Less(v) {
		t.Error("versions should compare by major, minor, then patch")
	}
	if _, err := ParseVersion("orb: command not found"); err == nil {
		t.Error("output without a version should fail")
	}
}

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
