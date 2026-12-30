package main

import (
	"testing"

	"golang.org/x/tools/go/analysis"
)

func TestDriverRegistersEveryRule(t *testing.T) {
	as := analyzers()
	if err := analysis.Validate(as); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"project_tmux_targets": true, "project_tmux_command_word": true, "project_refusal_kind": true,
		"project_container_pids_limit": true, "project_row_kind": true, "project_session_kind": true,
		"project_seat_member_type": true, "project_submit_unchecked": true, "project_start_decision": true,
		"project_screen_state_compared": true, "project_tmux_gone_text": true, "project_conversation_record": true,
		"project_record_file_by_name": true, "project_selector_parse": true, "project_seat_number_text": true,
		"project_teamchat_root_read": true, "project_checkout_config_pin": true, "project_record_launcher_exec": true,
		"project_pin_record_unconfirmed": true, "project_checkout_path_seam": true, "project_transcript_launcher": true,
		"project_record_removed_off_end": true, "project_checkout_root_climb": true,
		"project_old_source_dir": true, "project_stat_error_is_absence": true, "project_unit_name_literal": true,
		"project_launcher_bare_name": true,
		"project_run_cut_short":      true,
		"project_tmux_name_field":    true,
		"project_fuzzy_list_filter":  true,
	}
	for _, a := range as {
		delete(want, a.Name)
	}
	if len(want) != 0 {
		t.Fatalf("rules not registered: %v", want)
	}
}
