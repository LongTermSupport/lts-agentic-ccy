package gate

func literal() []string {
	return []string{"git", "ls-files", "-z"} // want `git command built outside`
}

func appended(paths []string) []string {
	return append([]string{"git", "ls-files", "--"}, paths...) // want `git command built outside`
}

const program = "git"

func constant(args []string) []string {
	return append([]string{program}, args...) // want `git command built outside`
}

func otherProgram() []string { return []string{"bash", "-c", "git status"} }

func argumentNotProgram() []string { return []string{"tool", "git"} }
