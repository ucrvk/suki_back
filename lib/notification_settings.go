package lib

import (
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// This is a server-side delivery preference, not a device permission request.
func (a *App) handleSysbookingNotificationUpdate(c *gin.Context) {
	session, err := a.requireSysbookingSession(c)
	if err != nil {
		return
	}
	var req struct {
		Notification *bool `json:"notification"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.Notification == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "notification must be a boolean"})
		return
	}
	if err := a.updateSysbookingSessionNotificationByToken(session.Token, *req.Notification); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "session not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save notification preference"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user_id": session.UserID, "notification_enabled": *req.Notification})
}

func (a *App) updateSysbookingSessionNotificationByToken(token string, enabled bool) error {
	result, err := a.db.Exec(`UPDATE sysbooking_sessions SET notification_enabled = ?, updated_at = ? WHERE token = ?`,
		boolToInt(enabled), time.Now().UTC().Format(time.RFC3339Nano), strings.TrimSpace(token))
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return sql.ErrNoRows
	}
	return nil
}
