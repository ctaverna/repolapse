package browser

import (
	"os"
	"testing"

	"github.com/ctaverna/repolapse/internal/testbrowser"
)

func TestMain(m *testing.M) {
	testbrowser.Main()
	os.Exit(m.Run())
}
