package listfilter_test

import (
	"context"
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/listfilter"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

type recorder struct{ got execx.Cmd }

func (r *recorder) Run(_ context.Context, c execx.Cmd) (execx.Result, error) {
	r.got = c
	return execx.Result{}, nil
}

// fzf is fuzzy unless told otherwise, and fuzzy lists a row that merely has the typed letters
// somewhere in order.
func TestAListFiltersOnWhatIsTyped(t *testing.T) {
	for name, want := range map[string][]string{
		"fzf": {"--ansi", "--exact", "--ignore-case"},
		"gum": {"--ansi"},
	} {
		r := &recorder{}
		if _, err := listfilter.Literal(r).Run(context.Background(), execx.Cmd{Name: name, Args: []string{"--ansi"}}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(r.got.Args, want) {
			t.Errorf("%s ran with %q, want %q", name, r.got.Args, want)
		}
	}
}
