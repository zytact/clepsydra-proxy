package management

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v8/internal/auth/antigravity"
)

func (h *Handler) SetAntigravityCLIUsage(latest func() *antigravity.CLIUsageSnapshot) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.antigravityCLIUsage = latest
	h.mu.Unlock()
}

func (h *Handler) GetAntigravityCLIUsage(c *gin.Context) {
	h.mu.Lock()
	latest := h.antigravityCLIUsage
	h.mu.Unlock()
	var snapshot *antigravity.CLIUsageSnapshot
	if latest != nil {
		snapshot = latest()
	}
	if snapshot == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "antigravity cli usage has not been read"})
		return
	}
	fetchedAt := snapshot.At.UTC().Format(time.RFC3339)
	if snapshot.Err != "" {
		c.JSON(http.StatusBadGateway, gin.H{"error": snapshot.Err, "fetched_at": fetchedAt})
		return
	}
	c.JSON(http.StatusOK, gin.H{"groups": snapshot.Usage.Groups, "fetched_at": fetchedAt})
}
