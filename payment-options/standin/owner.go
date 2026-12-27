package standin

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Install isolates the journal and replaces only the owner decision command.
func Install(t *testing.T, script string) *Stripe {
	t.Helper()
	real, e := exec.LookPath("bashy")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	fake := new(Stripe)
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	t.Setenv("PAYMENT_FIXTURE", server.URL)
	t.Setenv("PAYMENT_KEY", "")
	t.Setenv("BASHY_HOME", dir)
	t.Setenv("REAL_RUNNER", real)
	t.Setenv("SCRIPT", script)
	t.Setenv("DECISION", "pending")
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if e = os.WriteFile(filepath.Join(dir, "bashy"), []byte(delegate), 0700); e != nil {
		t.Fatal(e)
	}
	return fake
}

const delegate = `#!/bin/sh
unset BASHY_FLEET_TOKEN
case "$1" in
 --bashsharp) exec "$REAL_RUNNER" "$@";;
 payment-options) shift; exec "$REAL_RUNNER" --bashsharp "$SCRIPT" "$@";;
 approve) ;;
 *) exit 99;;
esac
[ -z "$PAYMENT_KEY" ] || exit 90
case "$2" in
 show) file="$BASHY_HOME/${3#key:}"
 [ -s "$file" ] || exit 1
 sed "s/STATE/$DECISION/" "$file";;
 request)
 shift 2
 while [ $# -gt 0 ]; do
 case "$1" in
 --title) title=$2;shift 2;;
 --key) key=$2;shift 2;;
 --ref) ref=$2;shift 2;;
 *) shift;;
 esac
 done
 printf '{"source":"needs","state":"STATE","need":{"key":"%s","kind":"decision","title":"%s","refs":["%s"],"risk":["money"]},"decision":{"option_id":"yes"}}' "$key" "$title" "$ref" > "$BASHY_HOME/$key";;
 *) exit 98;;
esac
`
