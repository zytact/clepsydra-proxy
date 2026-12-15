package antigravity

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/MoeForge/moego/json"
)

const CLILoginSource = "antigravity-cli"

var (
	ErrNoCLILogin      = errors.New("antigravity cli is not installed or not signed in")
	ErrCLIUsageNotRead = errors.New("antigravity cli usage has not been read")
)

const (
	cliUsageTimeout   = time.Minute
	cliUsageWaitDelay = 5 * time.Second
)

type CLIUsageBucket struct {
	BucketID          string  `json:"bucketId"`
	DisplayName       string  `json:"displayName,omitempty"`
	Description       string  `json:"description,omitempty"`
	Window            string  `json:"window,omitempty"`
	RemainingFraction float64 `json:"remainingFraction"`
	ResetTime         string  `json:"resetTime,omitempty"`
}

type CLIUsageGroup struct {
	DisplayName string           `json:"displayName"`
	Description string           `json:"description,omitempty"`
	Buckets     []CLIUsageBucket `json:"buckets"`
}

type CLIUsage struct {
	Groups []CLIUsageGroup `json:"groups"`
}

type CLIUsageSnapshot struct {
	Usage CLIUsage
	Err   string
	At    time.Time
}

type cliUsageOutput struct {
	Command struct {
		Data struct {
			Groups []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Buckets     []struct {
					ID                string   `json:"id"`
					Name              string   `json:"name"`
					Description       string   `json:"description"`
					Window            string   `json:"window"`
					RemainingFraction *float64 `json:"remaining_fraction"`
					ResetTime         string   `json:"reset_time"`
				} `json:"buckets"`
			} `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

func ParseCLIUsage(raw []byte) (CLIUsage, error) {
	var output cliUsageOutput
	if errUnmarshal := json.Unmarshal(raw, &output); errUnmarshal != nil {
		return CLIUsage{}, fmt.Errorf("parse agy usage: %w", errUnmarshal)
	}
	usage := CLIUsage{Groups: []CLIUsageGroup{}}
	for _, rawGroup := range output.Command.Data.Groups {
		group := CLIUsageGroup{DisplayName: rawGroup.Name, Description: rawGroup.Description, Buckets: []CLIUsageBucket{}}
		for _, rawBucket := range rawGroup.Buckets {
			if rawBucket.ID == "" || rawBucket.RemainingFraction == nil {
				continue
			}
			group.Buckets = append(group.Buckets, CLIUsageBucket{
				BucketID:          rawBucket.ID,
				DisplayName:       rawBucket.Name,
				Description:       rawBucket.Description,
				Window:            rawBucket.Window,
				RemainingFraction: *rawBucket.RemainingFraction,
				ResetTime:         meaningfulResetTime(rawBucket.ResetTime),
			})
		}
		if len(group.Buckets) > 0 {
			usage.Groups = append(usage.Groups, group)
		}
	}
	if len(usage.Groups) == 0 {
		return CLIUsage{}, errors.New("agy usage returned no quota buckets")
	}
	return usage, nil
}

func meaningfulResetTime(raw string) string {
	parsed, errParse := time.Parse(time.RFC3339, raw)
	if errParse != nil || parsed.Unix() <= 0 {
		return ""
	}
	return raw
}

func findAgy() (string, error) {
	path, errLook := exec.LookPath("agy")
	if errLook == nil {
		return path, nil
	}
	installed, ok := defaultAgyPath()
	if !ok {
		return "", errLook
	}
	return exec.LookPath(installed)
}

func ReadCLIUsage(ctx context.Context) (CLIUsage, error) {
	stdout, errRun := runAgy(ctx, cliUsageTimeout, "usage", "--json")
	if errRun != nil {
		return CLIUsage{}, errRun
	}
	return ParseCLIUsage(stdout)
}

func runAgy(ctx context.Context, timeout time.Duration, args ...string) ([]byte, error) {
	agy, errFind := findAgy()
	if errFind != nil {
		return nil, ErrNoCLILogin
	}
	home, errHome := os.UserHomeDir()
	if errHome != nil {
		return nil, fmt.Errorf("agy %s: resolve home directory: %w", args[0], errHome)
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, agy, args...)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), "AGY_CLI_DISABLE_AUTO_UPDATE=true")
	cmd.WaitDelay = cliUsageWaitDelay
	hideConsoleWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, errRun := cmd.Output()
	if errRun == nil {
		return stdout, nil
	}
	message := strings.TrimSpace(stderr.String())
	if strings.Contains(message, "Please sign in") {
		return stdout, ErrNoCLILogin
	}
	if message == "" {
		return stdout, fmt.Errorf("agy %s: %w", args[0], errRun)
	}
	return stdout, fmt.Errorf("agy %s: %s: %w", args[0], message, errRun)
}
