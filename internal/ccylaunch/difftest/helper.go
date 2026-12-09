package difftest

// RunHelper answers as the program the helper binary was started as: the Go front, or one of the
// fakes. It returns the exit status, and whether the name it was started as is one of them at
// all. Both read their sandbox from sandboxEnv, so a start outside a sandbox is not one.
//
// The helper (fakecmd) is built once for a test run, with the race detector and no coverage
// counters: every launcher scenario starts it dozens of times, and a start of the instrumented
// test binary costs hundreds of times as much.
func RunHelper() (int, bool) {
	if isFront() {
		return finish(runFront()), true
	}
	if tool, ok := fakeTool(); ok {
		return finish(runFake(tool)), true
	}
	return 0, false
}

// finish silences stderr after the answer is complete: a runtime may write a warning to stderr at
// exit, which the launcher may be reading.
func finish(code int) int {
	if err := silenceStderr(); err != nil {
		return fakeBroken
	}
	return code
}
