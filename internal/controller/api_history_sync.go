package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"

	"maccms-go/internal/service"
)

type historySyncEvent struct {
	Origin       string `json:"origin"`
	UserID       int    `json:"user_id"`
	Mid          int    `json:"mid"`
	VodID        int    `json:"vod_id"`
	EpisodeIndex int    `json:"episode_index"`
	PlayProgress int    `json:"play_progress"`
	PlayDuration int    `json:"play_duration"`
	UpdatedAt    int64  `json:"updated_at"`
}

const historySyncRedisChannel = "maccms:history:sync"

var historySyncNodeID = fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())

var historySyncHub = struct {
	mu      sync.Mutex
	subs    map[int]map[chan historySyncEvent]struct{}
	started bool
}{
	subs: map[int]map[chan historySyncEvent]struct{}{},
}

func publishHistorySync(userID int, ev historySyncEvent) {
	ev.UserID = userID
	ev.Origin = historySyncNodeID
	// local fanout first (works even without redis)
	dispatchHistorySyncLocal(ev)
	// cross-node fanout via Redis Pub/Sub
	if rdb := service.GetRedis(); rdb != nil {
		b, err := json.Marshal(ev)
		if err == nil {
			_ = rdb.Publish(context.Background(), historySyncRedisChannel, b).Err()
		}
	}
}

func dispatchHistorySyncLocal(ev historySyncEvent) {
	historySyncHub.mu.Lock()
	chans := historySyncHub.subs[ev.UserID]
	out := make([]chan historySyncEvent, 0, len(chans))
	for ch := range chans {
		out = append(out, ch)
	}
	historySyncHub.mu.Unlock()
	for _, ch := range out {
		select {
		case ch <- ev:
		default:
		}
	}
}

func ensureHistorySyncRedisSubscriber() {
	historySyncHub.mu.Lock()
	if historySyncHub.started {
		historySyncHub.mu.Unlock()
		return
	}
	historySyncHub.started = true
	historySyncHub.mu.Unlock()

	go func() {
		for {
			rdb := service.GetRedis()
			if rdb == nil {
				time.Sleep(3 * time.Second)
				continue
			}
			ctx := context.Background()
			sub := rdb.Subscribe(ctx, historySyncRedisChannel)
			ch := sub.Channel()
			for msg := range ch {
				var ev historySyncEvent
				if err := json.Unmarshal([]byte(msg.Payload), &ev); err != nil || ev.UserID <= 0 {
					continue
				}
				if ev.Origin == historySyncNodeID {
					continue // already delivered locally
				}
				dispatchHistorySyncLocal(ev)
			}
			_ = sub.Close()
			time.Sleep(2 * time.Second)
		}
	}()
}

func subscribeHistorySync(userID int) (chan historySyncEvent, func()) {
	ensureHistorySyncRedisSubscriber()
	ch := make(chan historySyncEvent, 8)
	historySyncHub.mu.Lock()
	if historySyncHub.subs[userID] == nil {
		historySyncHub.subs[userID] = map[chan historySyncEvent]struct{}{}
	}
	historySyncHub.subs[userID][ch] = struct{}{}
	historySyncHub.mu.Unlock()
	cancel := func() {
		historySyncHub.mu.Lock()
		if m := historySyncHub.subs[userID]; m != nil {
			delete(m, ch)
			if len(m) == 0 {
				delete(historySyncHub.subs, userID)
			}
		}
		historySyncHub.mu.Unlock()
		// do not close(ch) to avoid send-on-closed races; let GC collect
	}
	return ch, cancel
}

// HistoryStream GET /v1/user/history/stream (SSE)
func (c *AppApiController) HistoryStream(r *ghttp.Request) {
	userID := appUserID(r)
	if userID <= 0 {
		c.writeAppJSON(r, 1001, "未登录", nil)
		return
	}
	r.Response.Header().Set("Content-Type", "text/event-stream")
	r.Response.Header().Set("Cache-Control", "no-cache")
	r.Response.Header().Set("Connection", "keep-alive")
	r.Response.Header().Set("X-Accel-Buffering", "no")
	r.Response.WriteStatus(http.StatusOK)
	r.Response.Flush()

	ch, cancel := subscribeHistorySync(userID)
	defer cancel()

	fmt.Fprintf(r.Response.Writer, "event: ping\ndata: {}\n\n")
	r.Response.Flush()

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()
	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			fmt.Fprintf(r.Response.Writer, "event: ping\ndata: {}\n\n")
			r.Response.Flush()
		case ev, ok := <-ch:
			if !ok {
				return
			}
			b, _ := json.Marshal(ev)
			fmt.Fprintf(r.Response.Writer, "event: history\ndata: %s\n\n", b)
			r.Response.Flush()
		}
	}
}
