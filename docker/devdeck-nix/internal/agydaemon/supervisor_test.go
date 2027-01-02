package agydaemon

import "testing"

func TestParseRemoteControlStatus(t *testing.T) {
	activeOut := `Daemon status: active
Instance name: devdeck-agy (find it at https://antigravity.google.com)
Signed in as: user@example.com`
	active, name, account := parseRemoteControlStatus(activeOut)
	if !active || name != "devdeck-agy" || account != "user@example.com" {
		t.Fatalf("unexpected active parse: active=%v name=%q account=%q", active, name, account)
	}

	inactiveOut := `Daemon status: inactive
Instance name: umbrel-agy (find it at https://antigravity.google.com)
Signed in as: user@example.com`
	active, name, account = parseRemoteControlStatus(inactiveOut)
	if active || name != "umbrel-agy" || account != "user@example.com" {
		t.Fatalf("unexpected inactive parse: active=%v name=%q account=%q", active, name, account)
	}
}

func TestParseLoginAccount(t *testing.T) {
	got := parseLoginAccount("Signed in as tclatv04@gmail.com (Google OAuth).\n")
	if got != "tclatv04@gmail.com" {
		t.Fatalf("got %q", got)
	}
}

func TestSanitizeName(t *testing.T) {
	if sanitizeName("") != DefaultInstanceName {
		t.Fatalf("expected default")
	}
	if sanitizeName("  my-agy  ") != "my-agy" {
		t.Fatalf("expected trimmed name")
	}
}
