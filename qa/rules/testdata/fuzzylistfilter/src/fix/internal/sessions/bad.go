package sessions

import "github.com/LongTermSupport/lts-agentic-go-kit/ui"

func plain(r ui.Runner) []*ui.Picker {
	return []*ui.Picker{
		{Runner: r},   // want `project_fuzzy_list_filter`
		{Plain: true}, // want `project_fuzzy_list_filter`
	}
}

func value(r ui.Runner) ui.Picker {
	return ui.Picker{Runner: r} // want `project_fuzzy_list_filter`
}
