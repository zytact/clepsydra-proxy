package config

import "testing"

func TestAntigravityCLILoginKeepsFiveHourWindowRollingOnlyWhenSet(t *testing.T) {
	for raw, want := range map[string]bool{
		"oauth: {providers: {antigravity: {cli-login-quota: true}}}\n":                                                false,
		"oauth: {providers: {antigravity: {cli-login-quota: true, cli-login-keep-five-hour-window-rolling: true}}}\n": true,
	} {
		if errValidate := ValidateV8Config([]byte(raw)); errValidate != nil {
			t.Fatalf("%q: %v", raw, errValidate)
		}
		cfg, errParse := ParseConfigBytes([]byte(raw))
		if errParse != nil {
			t.Fatal(errParse)
		}
		if got := cfg.Antigravity.CLILoginKeepFiveHourWindowRolling; got != want {
			t.Errorf("%q: CLILoginKeepFiveHourWindowRolling = %v, want %v", raw, got, want)
		}
	}
}
