package challengeguide

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func goToolPath() string {
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	return "bashy"
}

func runGoList(t *testing.T, args ...string) []string {
	t.Helper()
	bin := goToolPath()
	cmdArgs := append([]string{"list"}, args...)
	if bin == "bashy" {
		cmdArgs = append([]string{"go", "list"}, args...)
	}
	cmd := exec.Command(bin, cmdArgs...)
	cmd.Env = append(os.Environ(), "GOWORK=off")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("GOWORK=off go list %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.Fields(string(out))
}

func TestStandaloneDeps(t *testing.T) {
	const bashy = "github.com/qiangli/bashy/"
	self := runGoList(t, "-f", "{{.ImportPath}}", ".")[0]
	module := runGoList(t, "-m")[0]
	for _, target := range []string{".", "./cmd/challenge-guide"} {
		for _, pkg := range runGoList(t, "-deps", target) {
			switch {
			case pkg == self, strings.HasPrefix(pkg, self+"/"):
				continue
			case strings.HasPrefix(pkg, bashy):
				if module != strings.TrimSuffix(bashy, "/") && (pkg == module || strings.HasPrefix(pkg, module+"/")) {
					continue
				}
				t.Errorf("links another bashy package: %s", pkg)
			case strings.HasPrefix(pkg, "github.com/qiangli/yoke/cmds/") && !strings.HasPrefix(pkg, "github.com/qiangli/yoke/cmds/internal/"):
				t.Errorf("links a yoke command package: %s", pkg)
			case strings.HasPrefix(pkg, "github.com/qiangli/coreutils/cmds/") && !strings.HasPrefix(pkg, "github.com/qiangli/coreutils/cmds/internal/"):
				t.Errorf("links a coreutils command package: %s", pkg)
			}
		}
	}
}
