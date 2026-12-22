package badclauderun

import (
	"slices"

	"fix/seat/internal/onesession"
)

const claudeFlag = "--claude"

func bare(desired string) []string {
	return []string{"teamchat", "run", "--claude", "--desired", desired} // want `a teamchat claude run without onesession.Env`
}

func joined(flags []string) []string {
	return slices.Concat([]string{"run", "--claude", "--kind", "host"}, flags) // want `a teamchat claude run without onesession.Env`
}

func appended(argv []string) []string {
	return append(argv, "run", "--claude") // want `a teamchat claude run without onesession.Env`
}

func named() []string {
	return []string{"run", claudeFlag} // want `a teamchat claude run without onesession.Env`
}

func forced(flags []string) ([]string, []string) {
	return slices.Concat([]string{"run", "--claude"}, flags), onesession.Env()
}

func elsewhere() []string {
	return onesession.Env()
}

func otherWords() []string {
	return []string{"run", "--rm", "--claude"}
}
