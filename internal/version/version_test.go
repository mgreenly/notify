package version_test

import (
	"testing"

	"github.com/mgreenly/notify/internal/version"
)

// R-R2K5-G2H4: Version is an exported constant of type string. Declaring a
// typed string constant from it compiles only if it is one; its value is
// release data and is not named here.
func TestVersionIsStringConstant(t *testing.T) {
	const v string = version.Version
	if got := v; got != version.Version {
		t.Fatalf("constant copy %q differs from version.Version %q", got, version.Version)
	}
}
