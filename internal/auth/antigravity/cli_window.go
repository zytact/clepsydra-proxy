package antigravity

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/MoeForge/moego/json"
	"github.com/google/uuid"
)

const (
	cliPingTimeout      = 2 * time.Minute
	cliPingPrintTimeout = "60s"
	cliCleanTimeout     = time.Minute
)

type cliPrintResult struct {
	ConversationID string `json:"conversation_id"`
	Status         string `json:"status"`
	Error          string `json:"error"`
}

func StartCLIWindow(ctx context.Context, model string) error {
	stdout, errPing := runAgy(ctx, cliPingTimeout, "--print", "OK", "--model", model, "--print-timeout", cliPingPrintTimeout, "--output-format", "json")
	if errPing != nil && len(stdout) == 0 {
		return errPing
	}
	var result cliPrintResult
	if errDecode := json.Unmarshal(stdout, &result); errDecode != nil {
		return errors.Join(errPing, fmt.Errorf("agy --print: unreadable output: %w", errDecode))
	}
	errClean := cleanCLIConversation(ctx, result.ConversationID)
	if errPing == nil && result.Status != "SUCCESS" {
		errPing = fmt.Errorf("agy --print: status %q: %s", result.Status, result.Error)
	}
	return errors.Join(errPing, errClean)
}

func cleanCLIConversation(ctx context.Context, conversationID string) error {
	if conversationID == "" {
		return nil
	}
	if _, errParse := uuid.Parse(conversationID); errParse != nil {
		return fmt.Errorf("agy --print: conversation id %q is not a uuid, left it in place", conversationID)
	}
	_, errClean := runAgy(ctx, cliCleanTimeout, "conversations", "clean", "--yes", conversationID)
	return errClean
}
