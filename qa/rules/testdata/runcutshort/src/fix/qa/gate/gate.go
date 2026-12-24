package gate

import "github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"

func neither(res proc.Result) bool {
	return res.Code == 0 // want `proc.Result.Code read.*CutShort`
}

func leftoverOnly(res proc.Result) bool {
	if res.Leftover {
		return false
	}
	return res.Code == 0 // want `proc.Result.Code read`
}

func timedOutOnly(res *proc.Result) int {
	if res.TimedOut {
		return 1
	}
	return res.Code // want `proc.Result.Code read`
}

func inClosure(res proc.Result) func() int {
	return func() int {
		return res.Code // want `proc.Result.Code read`
	}
}

func cutShort(res proc.Result) (int, error) {
	if err := res.CutShort(); err != nil {
		return 0, err
	}
	return res.Code, nil
}

func bothFields(res proc.Result) int {
	switch {
	case res.TimedOut:
		return 2
	case res.Leftover:
		return 3
	}
	return res.Code
}

func handedOn(res proc.Result) (string, proc.Result) { return res.Stdout, res }

type other struct{ Code int }

func otherCode(o other) int { return o.Code }
