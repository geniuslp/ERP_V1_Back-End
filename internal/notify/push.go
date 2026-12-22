package notify

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pusher sends Web Push messages (phone / desktop notifications while the ERP page is closed). It reads the
// subscriptions saved in push_subscription (migrations/057_push_subscription.sql).
type Pusher struct {
	db      *pgxpool.Pool
	pub     string
	priv    string
	subject string
}

// NewPusher returns nil when the VAPID keys are not configured (push is then simply off).
func NewPusher(db *pgxpool.Pool, pub, priv, subject string) *Pusher {
	if pub == "" || priv == "" {
		return nil
	}
	return &Pusher{db: db, pub: pub, priv: priv, subject: subject}
}

// PublicKey is what the browser needs to subscribe.
func (p *Pusher) PublicKey() string { return p.pub }

type pushPayload struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"` // app-relative (e.g. /pr/12); the service worker prefixes the app base path
	Tag   string `json:"tag"`  // one notification per document: a newer one replaces the older
	Badge *int   `json:"badge,omitempty"` // number on the app icon, same count as the bell
}

type subscription struct {
	id       int64
	endpoint string
	p256dh   string
	auth     string
}

// Send pushes one notification to every device the user subscribed. Dead subscriptions (404 / 410) are deleted.
func (p *Pusher) Send(ctx context.Context, userID int64, it Item) {
	rows, err := p.db.Query(ctx, `SELECT id, endpoint, p256dh, auth FROM push_subscription WHERE user_id = $1`, userID)
	if err != nil {
		log.Printf("push load subscriptions: %v", err)
		return
	}
	var subs []subscription
	for rows.Next() {
		var s subscription
		if err := rows.Scan(&s.id, &s.endpoint, &s.p256dh, &s.auth); err != nil {
			log.Printf("push scan: %v", err)
			continue
		}
		subs = append(subs, s)
	}
	rows.Close()
	if len(subs) == 0 {
		log.Printf("push: user %d has no subscription, notification %d not pushed", userID, it.ID)
		return
	}

	pl := pushPayload{ID: it.ID, Title: it.Title, Body: it.Message}
	if it.Link != nil {
		pl.Link = *it.Link
	}
	if it.DocType != nil && it.DocID != nil {
		pl.Tag = *it.DocType + ":" + itoa(*it.DocID)
	}
	// Unread, plus approval requests still waiting (the bell's count). On error the badge is simply left as it is.
	var badge int
	if err := p.db.QueryRow(ctx, `SELECT COUNT(*) FROM notification n WHERE n.user_id = $1 AND (n.is_read = false OR `+PendingExpr+`)`,
		userID).Scan(&badge); err != nil {
		log.Printf("push badge count: %v", err)
	} else {
		pl.Badge = &badge
	}
	body, _ := json.Marshal(pl)

	var wg sync.WaitGroup
	for _, s := range subs {
		wg.Add(1)
		go func(s subscription) {
			defer wg.Done()
			resp, err := webpush.SendNotificationWithContext(ctx, body, &webpush.Subscription{
				Endpoint: s.endpoint,
				Keys:     webpush.Keys{P256dh: s.p256dh, Auth: s.auth},
			}, &webpush.Options{
				Subscriber:      p.subject,
				VAPIDPublicKey:  p.pub,
				VAPIDPrivateKey: p.priv,
				TTL:             24 * 60 * 60,
				Urgency:         webpush.UrgencyHigh,
			})
			if err != nil {
				log.Printf("push send (sub %d): %v", s.id, err)
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
				if _, err := p.db.Exec(context.Background(), `DELETE FROM push_subscription WHERE id = $1`, s.id); err != nil {
					log.Printf("push delete expired sub %d: %v", s.id, err)
				}
				return
			}
			if resp.StatusCode >= 300 {
				b, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
				log.Printf("push send (sub %d): push service answered %d %s", s.id, resp.StatusCode, string(b))
				return
			}
			log.Printf("push: sent notification %d to sub %d (push service answered %d)", it.ID, s.id, resp.StatusCode)
		}(s)
	}
	wg.Wait()
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// ProbeResult is what the push service answered for one device of a test notification.
type ProbeResult struct {
	SubID  int64  `json:"sub_id"`
	Token  string `json:"token"`
	Status int    `json:"status"` // HTTP status from the push service (0 = could not reach it)
	OK     bool   `json:"ok"`
	Gone   bool   `json:"gone"` // subscription expired: it has been deleted
	Error  string `json:"error,omitempty"`
}

// ProbeTarget is one device to test.
type ProbeTarget struct {
	SubID    int64
	Endpoint string
	P256dh   string
	Auth     string
	Token    string
	AckURL   string // the service worker POSTs here when the message arrives
}

// Probe sends a test notification to one device and reports the result (nothing is written to notification).
func (p *Pusher) Probe(ctx context.Context, t ProbeTarget, title, body string) ProbeResult {
	res := ProbeResult{SubID: t.SubID, Token: t.Token}
	// force: show the banner even when the app is open on that device (see public/sw.js).
	payload, _ := json.Marshal(map[string]any{
		"title": title, "body": body, "link": "", "tag": "push-test", "force": true, "ack_url": t.AckURL,
	})
	resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
		Endpoint: t.Endpoint,
		Keys:     webpush.Keys{P256dh: t.P256dh, Auth: t.Auth},
	}, &webpush.Options{
		Subscriber:      p.subject,
		VAPIDPublicKey:  p.pub,
		VAPIDPrivateKey: p.priv,
		TTL:             10 * 60,
		Urgency:         webpush.UrgencyHigh,
	})
	if err != nil {
		res.Error = "ติดต่อบริการแจ้งเตือนไม่ได้"
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		res.Gone = true
		res.Error = "การสมัครรับหมดอายุ (ลบออกแล้ว)"
		_, _ = p.db.Exec(context.Background(), `DELETE FROM push_subscription WHERE id = $1`, t.SubID)
	case resp.StatusCode >= 300:
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
		res.Error = string(b)
	default:
		res.OK = true
	}
	return res
}
