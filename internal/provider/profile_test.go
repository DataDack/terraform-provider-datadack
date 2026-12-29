package provider_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/DataDack/datadack-go/datadacktest"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	pt "github.com/DataDack/terraform-provider-datadack/internal/providertest"
)

// fakeCLI stands in for ddc: it knows the profile "work" only.
const fakeCLI = `#!/bin/sh
while [ $# -gt 0 ]; do
  case "$1" in
    --profile) profile=$2; shift ;;
    --endpoint) endpoint=$2; shift ;;
  esac
  shift
done
if [ "$profile" != work ]; then
  echo "Error: profile \"$profile\" is not signed in; run: ddc login" >&2
  exit 3
fi
echo "{\"access_token\":\"test-token\",\"expires_at\":\"2099-01-01T00:00:00Z\",\"account_id\":\"` + datadacktest.AccountID + `\",\"endpoint\":\"$endpoint\"}"
`

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ddc")
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "ddc"), []byte(fakeCLI), 0o700)
	}
	if err == nil {
		err = os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	if err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in for ddc is a shell script")
	}
	with := func(settings string) string {
		return "provider \"datadack\" {\n" + settings + "\n}\ndata \"datadack_availability_zones\" \"all\" {}\n"
	}
	wrong := "sk_wrongwrongwrongwrongwrongwrongwrong"
	pt.RunWithKey(t, datadacktest.New(t), wrong, // in the files, a profile wins over the environment's key
		resource.TestStep{Config: with(`profile = "home"`), ExpectError: pt.Matches(`profile "home" is not signed in; run: ddc login`)},
		resource.TestStep{Config: with("profile = \"work\"\naccess_key = \"" + wrong + "\""), ExpectError: pt.Matches("Set access_key or profile, not both")},
		resource.TestStep{Config: with(`profile = "work"`)},
	)
}
