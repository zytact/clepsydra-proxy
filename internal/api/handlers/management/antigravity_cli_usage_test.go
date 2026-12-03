package management

import (
	"net/http"
	"testing"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
)

func TestGetAntigravityCLIUsage(t *testing.T) {
	at := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	usage := antigravity.CLIUsage{Groups: []antigravity.CLIUsageGroup{{
		DisplayName: "Gemini Models",
		Buckets:     []antigravity.CLIUsageBucket{{BucketID: "gemini-5h", Window: "5h", RemainingFraction: 0.5, ResetTime: "2026-12-03T11:06:55Z"}},
	}}}
	for name, tc := range map[string]struct {
		snapshot *antigravity.CLIUsageSnapshot
		status   int
		body     string
	}{
		"never read": {nil, http.StatusServiceUnavailable, `{"error":"antigravity cli usage has not been read"}`},
		"failed":     {&antigravity.CLIUsageSnapshot{Err: "agy usage: boom", At: at}, http.StatusBadGateway, `{"error":"agy usage: boom","fetched_at":"2026-12-03T06:00:00Z"}`},
		"read": {&antigravity.CLIUsageSnapshot{Usage: usage, At: at}, http.StatusOK,
			`{"fetched_at":"2026-12-03T06:00:00Z","groups":[{"displayName":"Gemini Models","buckets":[{"bucketId":"gemini-5h","window":"5h","remainingFraction":0.5,"resetTime":"2026-12-03T11:06:55Z"}]}]}`},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := newQuotaOnlyHandler(t)
			h.SetAntigravityCLIUsage(func() *antigravity.CLIUsageSnapshot { return tc.snapshot })
			rec := serveQuotaOnly(h.GetAntigravityCLIUsage, http.MethodGet, "/v8/management/antigravity-cli/usage", "")
			if rec.Code != tc.status {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			var got, want any
			if errGot := json.Unmarshal(rec.Body.Bytes(), &got); errGot != nil {
				t.Fatal(errGot)
			}
			if errWant := json.Unmarshal([]byte(tc.body), &want); errWant != nil {
				t.Fatal(errWant)
			}
			gotJSON, _ := json.Marshal(got)
			wantJSON, _ := json.Marshal(want)
			if string(gotJSON) != string(wantJSON) {
				t.Fatalf("body %s, want %s", gotJSON, wantJSON)
			}
		})
	}
}
