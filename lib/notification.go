package lib

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"
)

// Notification describes a business event independently of its delivery channel.
// UserID addresses one user; Topic addresses subscribers of a shared event.
// Transport credentials are resolved by the sender, never included in this payload.
type Notification struct {
	Type   string
	UserID string
	Topic  string
	Title  string
	Body   string
	Data   map[string]string
}

// NotificationSender can be implemented by ServerChan or another server-side channel.
// Implementations must honor context cancellation and user subscription preferences.
type NotificationSender interface {
	Send(context.Context, Notification) error
}

func (a *App) sendNotification(message Notification) error {
	if a.cfg.NotificationSender == nil {
		log.Printf("[notification] skipped type=%s: no sender configured", message.Type)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return a.cfg.NotificationSender.Send(ctx, message)
}

func (a *App) sendBookingOpenNotification() error {
	return a.sendNotification(Notification{Type: "booking_open", Topic: "booking_open", Title: "预约开放了", Body: "预约已开放，可以前往预约。", Data: map[string]string{"type": "booking_open", "time": time.Now().UTC().Format(time.RFC3339)}})
}

func (a *App) sendSysbookingDirectMessage(sessionRecord sysbookingSessionRecord, title, body string, data map[string]string) error {
	if !sessionRecord.NotificationEnabled {
		return nil
	}
	return a.sendNotification(Notification{UserID: sessionRecord.UserID, Title: title, Body: body, Type: data["type"], Data: data})
}

func (a *App) notifyBookingSuccess(sessionRecord sysbookingSessionRecord, maid Maid, timeSlotLabel string) error {
	return a.sendSysbookingDirectMessage(sessionRecord, "预约成功", fmt.Sprintf("%s %s 已成功预约", strings.TrimSpace(maid.Name), timeSlotLabel), map[string]string{
		"type":       "booking_success",
		"maid_id":    strings.TrimSpace(maid.ID),
		"maid_vrcid": strings.TrimSpace(maid.VRCID),
		"time_slot":  timeSlotLabel,
	})
}

func (a *App) notifyBookingTokenInvalid(sessionRecord sysbookingSessionRecord, maid Maid, timeSlotLabel string) error {
	return a.sendSysbookingDirectMessage(sessionRecord, "预约 token 失效", fmt.Sprintf("%s %s 的预约 token 失效，请重新登录补充 token", strings.TrimSpace(maid.Name), timeSlotLabel), map[string]string{
		"type":       "booking_token_invalid",
		"maid_id":    strings.TrimSpace(maid.ID),
		"maid_vrcid": strings.TrimSpace(maid.VRCID),
		"time_slot":  timeSlotLabel,
	})
}

func (a *App) notifySysbookingSessionRefreshInvalid(session sysbookingSessionRecord) error {
	return a.sendSysbookingDirectMessage(session, "登录 token 失效", "请重新登录以继续自动预约", map[string]string{"type": "session_refresh_invalid"})
}
