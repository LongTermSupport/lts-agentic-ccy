package ccylaunch

import "testing"

func TestParallel(t *testing.T) {
	t.Parallel()
}

func TestSerial(t *testing.T) { // want `TestSerial does not call t.Parallel`
	t.Log("alone")
}

func TestOnlyItsSubtestIsParallel(t *testing.T) { // want `TestOnlyItsSubtestIsParallel does not call t.Parallel`
	t.Run("case", func(t *testing.T) { t.Parallel() })
}

// Named in the rule's table, with its reason.
func TestUsableRelativePath(t *testing.T) {
	t.Chdir(t.TempDir())
}

func TestMain(m *testing.M) { m.Run() }

func helper(t *testing.T) { t.Helper() }
