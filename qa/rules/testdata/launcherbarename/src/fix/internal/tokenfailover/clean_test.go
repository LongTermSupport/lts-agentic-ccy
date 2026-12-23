package tokenfailover

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A test names the program its fake runner answers for.
func TestFake(t *testing.T) {
	_ = execx.Cmd{Name: "ccy"}
}
