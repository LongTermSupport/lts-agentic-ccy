package tmuxname

const (
	spaced  = "#{session_name} #{session_attached} #{session_path}" // want "end a session name with ':'"
	piped   = "#{session_name}|#{pane_pid}"                         // want "end a session name with ':'"
	colon   = "#{session_name}:#{session_attached}:#{session_path}"
	oneLast = "#{session_name} #{pane_pid}"
	last    = "#{pane_pid} #{session_name}"
	alone   = "#{session_name}"
	unnamed = "#{session_attached} #{session_path}"
)

var twice = "#{session_name}:#{session_name} x y" // want "end a session name with ':'"
