package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"erp-api/internal/auth"
	"erp-api/internal/config"
	"erp-api/internal/middleware"
	"erp-api/internal/notify"

	"github.com/gofiber/contrib/websocket"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NotificationHandler serves the bell: REST list / mark-read, and the WebSocket that pushes new rows live
// (see internal/notify and migrations/053_notification.sql).
type NotificationHandler struct {
	db   *pgxpool.Pool
	cfg  *config.Config
	Hub  *notify.Hub
	auth *auth.Service

	pusher *notify.Pusher // nil when VAPID keys are not configured
}

func NewNotificationHandler(db *pgxpool.Pool, cfg *config.Config) *NotificationHandler {
	h := &NotificationHandler{db: db, cfg: cfg, Hub: notify.NewHub(), auth: auth.NewService(cfg)}
	h.pusher = notify.NewPusher(db, cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject)
	h.Hub.SetPusher(h.pusher)
	if h.pusher == nil {
		log.Println("web push: VAPID keys not set, push notifications are off")
	}
	return h
}

// PushPublicKey godoc
// @Summary      VAPID public key the browser needs to subscribe to Web Push (enabled=false when push is off)
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /notifications/push/public-key [get]
func (h *NotificationHandler) PushPublicKey(c *fiber.Ctx) error {
	if h.pusher == nil {
		return c.JSON(fiber.Map{"success": true, "enabled": false, "public_key": ""})
	}
	return c.JSON(fiber.Map{"success": true, "enabled": true, "public_key": h.pusher.PublicKey()})
}

type pushSubscribeReq struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

// PushSubscribe godoc
// @Summary      Save this device's Web Push subscription for the current user
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /notifications/push/subscribe [post]
func (h *NotificationHandler) PushSubscribe(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	if h.pusher == nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "ระบบยังไม่เปิดใช้การแจ้งเตือนบนมือถือ")
	}
	var req pushSubscribeReq
	if err := c.BodyParser(&req); err != nil || req.Endpoint == "" || req.Keys.P256dh == "" || req.Keys.Auth == "" {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลการสมัครรับแจ้งเตือนไม่ถูกต้อง")
	}
	ua := c.Get("User-Agent")
	if len(ua) > 300 {
		ua = ua[:300]
	}
	// The same browser can be used by another account later: the endpoint then moves to the user who is signed in now.
	_, err := h.db.Exec(context.Background(), `
		INSERT INTO push_subscription (user_id, endpoint, p256dh, auth, user_agent)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE
		   SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, user_agent = EXCLUDED.user_agent`,
		claims.UserID, req.Endpoint, req.Keys.P256dh, req.Keys.Auth, ua)
	if err != nil {
		log.Printf("push subscribe: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	return c.JSON(fiber.Map{"success": true})
}

// PushUnsubscribe godoc
// @Summary      Remove this device's Web Push subscription
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /notifications/push/unsubscribe [post]
func (h *NotificationHandler) PushUnsubscribe(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := c.BodyParser(&req); err != nil || req.Endpoint == "" {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	if _, err := h.db.Exec(context.Background(), `DELETE FROM push_subscription WHERE endpoint = $1 AND user_id = $2`,
		req.Endpoint, claims.UserID); err != nil {
		log.Printf("push unsubscribe: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	return c.JSON(fiber.Map{"success": true})
}

// StartListener begins the pg LISTEN loop in the background.
func (h *NotificationHandler) StartListener() {
	go h.Hub.Listen(context.Background(), h.cfg.DatabaseURL, h.db)
}

// StartCalendarReminders writes the 30-days-before-On-site notifications (fn_calendar_reminders, migration 110) at
// start-up and then every hour. The function remembers what it already reminded, so running it often is harmless.
func (h *NotificationHandler) StartCalendarReminders() {
	go func() {
		for {
			var n int
			if err := h.db.QueryRow(context.Background(), `SELECT fn_calendar_reminders()`).Scan(&n); err != nil {
				log.Printf("calendar reminders (migration 110 applied?): %v", err)
			} else if n > 0 {
				log.Printf("calendar reminders: %d PO date(s)", n)
			}
			time.Sleep(time.Hour)
		}
	}()
}

// List godoc
// @Summary      My notifications (newest first)
// @Tags         Notifications
// @Security     BearerAuth
// @Param        unread_only query bool false "only unread"
// @Param        limit       query int  false "default 30, max 100"
// @Router       /notifications [get]
func (h *NotificationHandler) List(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	limit := c.QueryInt("limit", 30)
	if limit < 1 || limit > 100 {
		limit = 30
	}
	// A result notification (approved / rejected / payable) disappears once read; only "waiting for approval" rows
	// outlive being read (until the document is decided, see migration 054).
	q := `SELECT ` + notify.Columns + ` FROM notification n WHERE n.user_id = $1 AND (n.type = 'APPROVAL_REQUEST' OR n.is_read = false)`
	if c.QueryBool("unread_only", false) {
		q += ` AND (n.is_read = false OR ` + notify.PendingExpr + `)`
	}
	q += ` ORDER BY n.created_at DESC, n.id DESC LIMIT $2`
	rows, err := h.db.Query(context.Background(), q, claims.UserID, limit)
	if err != nil {
		log.Printf("notification list: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดการแจ้งเตือนได้ กรุณาลองใหม่อีกครั้ง")
	}
	defer rows.Close()
	items := []notify.Item{}
	for rows.Next() {
		var it notify.Item
		if err := rows.Scan(&it.ID, &it.Type, &it.Title, &it.Message, &it.DocType, &it.DocID, &it.DocNo, &it.Link,
			&it.IsRead, &it.CreatedAt, &it.ReadAt, &it.Pending); err != nil {
			log.Printf("notification scan: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดการแจ้งเตือนได้ กรุณาลองใหม่อีกครั้ง")
		}
		items = append(items, it)
	}
	var unread int
	_ = h.db.QueryRow(context.Background(), `SELECT COUNT(*) FROM notification WHERE user_id=$1 AND is_read=false`,
		claims.UserID).Scan(&unread)
	return c.JSON(fiber.Map{"success": true, "data": items, "unread": unread})
}

// MarkRead godoc
// @Summary      Mark one notification as read
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /notifications/{id}/read [put]
func (h *NotificationHandler) MarkRead(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "id ไม่ถูกต้อง")
	}
	// Reading removes a result notification; an approval request is only marked read (it stays until decided).
	if _, err := h.db.Exec(context.Background(), `DELETE FROM notification WHERE id=$1 AND user_id=$2 AND type <> 'APPROVAL_REQUEST'`,
		id, claims.UserID); err == nil {
		_, err = h.db.Exec(context.Background(),
			`UPDATE notification SET is_read=true, read_at=NOW() WHERE id=$1 AND user_id=$2 AND type = 'APPROVAL_REQUEST' AND is_read=false`,
			id, claims.UserID)
		if err != nil {
			log.Printf("notification read: %v", err)
			return fiber.NewError(fiber.StatusInternalServerError, "บันทึกไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
		}
	} else {
		log.Printf("notification read: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	return c.JSON(fiber.Map{"success": true})
}

// MarkAllRead godoc
// @Summary      Mark all my notifications as read
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /notifications/read-all [put]
func (h *NotificationHandler) MarkAllRead(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "unauthorized")
	}
	if _, err := h.db.Exec(context.Background(), `DELETE FROM notification WHERE user_id=$1 AND type <> 'APPROVAL_REQUEST'`, claims.UserID); err != nil {
		log.Printf("notification read-all: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	if _, err := h.db.Exec(context.Background(),
		`UPDATE notification SET is_read=true, read_at=NOW() WHERE user_id=$1 AND type = 'APPROVAL_REQUEST' AND is_read=false`, claims.UserID); err != nil {
		log.Printf("notification read-all: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "บันทึกไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	}
	return c.JSON(fiber.Map{"success": true})
}

// wsConn serialises writes to one socket (a connection allows a single concurrent writer).
type wsConn struct {
	mu sync.Mutex
	c  *websocket.Conn
}

func (w *wsConn) Send(b []byte) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	_ = w.c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return w.c.WriteMessage(websocket.TextMessage, b)
}

// WSAuth validates the access token for the upgrade request. Browsers cannot set an Authorization header on a
// WebSocket, so the token comes in the query string (?token=...).
func (h *NotificationHandler) WSAuth(c *fiber.Ctx) error {
	if !websocket.IsWebSocketUpgrade(c) {
		return fiber.ErrUpgradeRequired
	}
	claims, err := h.auth.ValidateAccessToken(c.Query("token"))
	if err != nil || claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid or expired token")
	}
	c.Locals("ws_user_id", claims.UserID)
	return c.Next()
}

// WS is the live channel. The server pings every 30s and drops a client that stops answering; the client only
// needs to keep the connection open (anything it sends is ignored).
func (h *NotificationHandler) WS() fiber.Handler {
	return websocket.New(func(c *websocket.Conn) {
		userID, _ := c.Locals("ws_user_id").(int64)
		if userID == 0 {
			_ = c.Close()
			return
		}
		conn := &wsConn{c: c}
		h.Hub.Add(userID, conn)
		defer func() { h.Hub.Remove(userID, conn); _ = c.Close() }()

		const idle = 70 * time.Second
		_ = c.SetReadDeadline(time.Now().Add(idle))
		c.SetPongHandler(func(string) error { return c.SetReadDeadline(time.Now().Add(idle)) })

		done := make(chan struct{})
		defer close(done)
		go func() {
			t := time.NewTicker(30 * time.Second)
			defer t.Stop()
			for {
				select {
				case <-done:
					return
				case <-t.C:
					conn.mu.Lock()
					err := c.WriteControl(websocket.PingMessage, nil, time.Now().Add(10*time.Second))
					conn.mu.Unlock()
					if err != nil {
						return
					}
				}
			}
		}()

		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
			_ = c.SetReadDeadline(time.Now().Add(idle))
		}
	})
}

// Admin page "ตรวจสอบการแจ้งเตือนมือถือ" (MENU_ADMIN_PUSH_DEVICES): who has a Web Push subscription, and a test
// push per user. A device reports back through the public ack route with a one-time random token; the tokens are
// kept in memory only (a test is looked at within a minute or so).

const pushAckTTL = 10 * time.Minute

type pushAck struct {
	created time.Time
	ackedAt *time.Time
}

var (
	pushAckMu sync.Mutex
	pushAcks  = map[string]*pushAck{}
)

func newPushAckToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	pushAckMu.Lock()
	defer pushAckMu.Unlock()
	for k, v := range pushAcks {
		if time.Since(v.created) > pushAckTTL {
			delete(pushAcks, k)
		}
	}
	pushAcks[token] = &pushAck{created: time.Now()}
	return token, nil
}

type pushDevice struct {
	ID          int64     `json:"id"`
	UserAgent   string    `json:"user_agent"`
	PushService string    `json:"push_service"`
	CreatedAt   time.Time `json:"created_at"`
}

type pushUser struct {
	UserID   int64        `json:"user_id"`
	Username string       `json:"username"`
	FullName string       `json:"full_name"`
	DeptCode string       `json:"dept_code"`
	Devices  []pushDevice `json:"devices"`
}

// PushAdminList godoc
// @Summary      Active users and the devices they subscribed for push notifications
// @Description  Every active user is listed (devices = [] when not subscribed). Keys and the full endpoint are never returned.
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /admin/push-devices [get]
func (h *NotificationHandler) PushAdminList(c *fiber.Ctx) error {
	failed := fiber.NewError(fiber.StatusInternalServerError, "ไม่สามารถโหลดข้อมูลอุปกรณ์ได้ กรุณาลองใหม่อีกครั้ง")
	rows, err := h.db.Query(context.Background(), `
		SELECT u.id, u.username, COALESCE(u.full_name,''), COALESCE(u.dept_code,''),
		       ps.id, COALESCE(ps.user_agent,''), split_part(ps.endpoint, '/', 3), ps.created_at
		FROM users u
		LEFT JOIN push_subscription ps ON ps.user_id = u.id
		WHERE u.is_active = true
		ORDER BY COALESCE(u.full_name,''), u.id, ps.created_at DESC`)
	if err != nil {
		log.Printf("push admin list: %v", err)
		return failed
	}
	defer rows.Close()
	users := []*pushUser{}
	for rows.Next() {
		var u pushUser
		var subID *int64
		var ua string
		var service *string
		var created *time.Time
		if err := rows.Scan(&u.UserID, &u.Username, &u.FullName, &u.DeptCode, &subID, &ua, &service, &created); err != nil {
			log.Printf("push admin scan: %v", err)
			return failed
		}
		if n := len(users); n == 0 || users[n-1].UserID != u.UserID {
			u.Devices = []pushDevice{}
			users = append(users, &u)
		}
		if subID != nil {
			last := users[len(users)-1]
			d := pushDevice{ID: *subID, UserAgent: ua}
			if service != nil {
				d.PushService = *service
			}
			if created != nil {
				d.CreatedAt = *created
			}
			last.Devices = append(last.Devices, d)
		}
	}
	if rows.Err() != nil {
		return failed
	}
	return c.JSON(fiber.Map{"success": true, "enabled": h.pusher != nil, "data": users})
}

// PushAdminTest godoc
// @Summary      Send a test push notification to every device of one user
// @Description  Body {"api_base": "https://host/erp/api/v1"} = where the device should report back. Returns one result per device with a token for GET /admin/push-devices/acks.
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /admin/push-devices/{userId}/test [post]
func (h *NotificationHandler) PushAdminTest(c *fiber.Ctx) error {
	if h.pusher == nil {
		return fiber.NewError(fiber.StatusServiceUnavailable, "ระบบยังไม่เปิดใช้การแจ้งเตือนบนมือถือ")
	}
	userID, err := strconv.ParseInt(c.Params("userId"), 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "รหัสผู้ใช้ไม่ถูกต้อง")
	}
	var req struct {
		APIBase string `json:"api_base"`
	}
	if err := c.BodyParser(&req); err != nil ||
		!(strings.HasPrefix(req.APIBase, "https://") || strings.HasPrefix(req.APIBase, "http://")) {
		return fiber.NewError(fiber.StatusBadRequest, "ข้อมูลไม่ถูกต้อง")
	}
	base := strings.TrimRight(req.APIBase, "/")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	failed := fiber.NewError(fiber.StatusInternalServerError, "ส่งทดสอบไม่สำเร็จ กรุณาลองใหม่อีกครั้ง")
	rows, err := h.db.Query(ctx, `
		SELECT ps.id, ps.endpoint, ps.p256dh, ps.auth
		FROM push_subscription ps JOIN users u ON u.id = ps.user_id AND u.is_active = true
		WHERE ps.user_id = $1 ORDER BY ps.created_at DESC`, userID)
	if err != nil {
		log.Printf("push test load: %v", err)
		return failed
	}
	targets := []notify.ProbeTarget{}
	for rows.Next() {
		var t notify.ProbeTarget
		if err := rows.Scan(&t.SubID, &t.Endpoint, &t.P256dh, &t.Auth); err != nil {
			rows.Close()
			return failed
		}
		targets = append(targets, t)
	}
	rows.Close()
	if len(targets) == 0 {
		return fiber.NewError(fiber.StatusBadRequest, "ผู้ใช้นี้ยังไม่มีอุปกรณ์ที่เปิดรับแจ้งเตือน")
	}

	body := "ส่งเมื่อ " + time.Now().Format("15:04:05") + " — ถ้าเห็นข้อความนี้ แปลว่าเครื่องรับแจ้งเตือนได้"
	results := make([]notify.ProbeResult, len(targets))
	var wg sync.WaitGroup
	for i := range targets {
		token, err := newPushAckToken()
		if err != nil {
			return failed
		}
		targets[i].Token = token
		targets[i].AckURL = base + "/push-ack/" + token
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i] = h.pusher.Probe(ctx, targets[i], "ทดสอบการแจ้งเตือน ERP", body)
		}(i)
	}
	wg.Wait()
	return c.JSON(fiber.Map{"success": true, "data": results})
}

// PushAdminAcks godoc
// @Summary      Which test notifications the devices have confirmed receiving
// @Description  ?tokens=a,b,c (from the test call). Returns {token: acknowledged time} for the confirmed ones.
// @Tags         Notifications
// @Security     BearerAuth
// @Router       /admin/push-devices/acks [get]
func (h *NotificationHandler) PushAdminAcks(c *fiber.Ctx) error {
	out := map[string]time.Time{}
	pushAckMu.Lock()
	defer pushAckMu.Unlock()
	for _, t := range strings.Split(c.Query("tokens"), ",") {
		if a, ok := pushAcks[t]; ok && a.ackedAt != nil {
			out[t] = *a.ackedAt
		}
	}
	return c.JSON(fiber.Map{"success": true, "data": out})
}

// PushAck godoc
// @Summary      A device confirms that a test notification arrived
// @Description  Public (called by the service worker, which has no login token). Only a known, unexpired one-time token has any effect.
// @Tags         Notifications
// @Router       /push-ack/{token} [post]
func (h *NotificationHandler) PushAck(c *fiber.Ctx) error {
	pushAckMu.Lock()
	defer pushAckMu.Unlock()
	if a, ok := pushAcks[c.Params("token")]; ok && a.ackedAt == nil && time.Since(a.created) <= pushAckTTL {
		now := time.Now()
		a.ackedAt = &now
	}
	return c.SendStatus(fiber.StatusNoContent)
}
