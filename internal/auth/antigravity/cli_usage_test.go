package antigravity

import (
	"reflect"
	"testing"
)

func TestParseCLIUsage(t *testing.T) {
	raw := []byte(`{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","description":"Models within this group: Gemini 4 Neon","buckets":[
			{"id":"gemini-weekly","name":"Weekly Limit Remaining","window":"weekly","remaining_fraction":0.78,"reset_time":"2026-12-08T06:04:46Z"},
			{"id":"gemini-5h","name":"Five Hour Limit Remaining","window":"5h","remaining_fraction":1,"reset_time":"1970-01-01T00:00:00Z"},
			{"id":"no-fraction","window":"5h"}]},
		{"name":"Empty","buckets":[]}]}}}`)
	usage, errParse := ParseCLIUsage(raw)
	if errParse != nil {
		t.Fatal(errParse)
	}
	want := CLIUsage{Groups: []CLIUsageGroup{{
		DisplayName: "Gemini Models",
		Description: "Models within this group: Gemini 4 Neon",
		Buckets: []CLIUsageBucket{
			{BucketID: "gemini-weekly", DisplayName: "Weekly Limit Remaining", Window: "weekly", RemainingFraction: 0.78, ResetTime: "2026-12-08T06:04:46Z"},
			{BucketID: "gemini-5h", DisplayName: "Five Hour Limit Remaining", Window: "5h", RemainingFraction: 1},
		},
	}}}
	if !reflect.DeepEqual(usage, want) {
		t.Fatalf("ParseCLIUsage = %+v, want %+v", usage, want)
	}
}

func TestParseCLIUsageRejectsOutputWithoutBuckets(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":   `Error: Please sign in`,
		"no command": `{"status":"SUCCESS"}`,
		"no buckets": `{"command":{"data":{"groups":[{"name":"Gemini Models","buckets":[]}]}}}`,
	} {
		if _, errParse := ParseCLIUsage([]byte(raw)); errParse == nil {
			t.Errorf("%s: ParseCLIUsage succeeded", name)
		}
	}
}
