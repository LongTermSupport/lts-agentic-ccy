package tmuxname

const (
	spaced  = "#{session_name} #{session_attached} #{session_path}" // want "end a session name with ':'"
	piped   = "#{session_name}|#{pane_pid}"                         // want "end a session name with ':'"
	colon   = "#{session_name}:#{session_attached}:#{session_path}"
	oneLast = "#{session_name} #{session_path}"       // want "end a session name with ':'"
	last    = "#{pane_current_path} #{session_name}" // want "end a session name with ':'"
	ended   = "#{session_name}:#{pane_pid}"
	alone   = "#{session_name}"
	unnamed = "#{session_attached} #{session_path}"
)

var twice = "#{session_name}:#{session_name} x y" // want "end a session name with ':'"
