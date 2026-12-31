//go:build integration

package waitlist

import (
	"os"
	"testing"

	"github.com/eventflow/eventflow/libs/go/testx"
)

func TestMain(m *testing.M) {
	code := m.Run()
	testx.Shutdown()
	os.Exit(code)
}
