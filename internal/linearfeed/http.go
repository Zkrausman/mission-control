package linearfeed

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

const endpoint = "https://api.linear.app/graphql"
const maxResponse = 1 << 20

type reader struct {
	client *http.Client
	wait   func(context.Context, time.Duration) bool
}

func pause(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Never shorten a server cooldown to fit our budget. A long wait ends this refresh.
func retryDelay(header string, now time.Time, attempt int) (time.Duration, bool) {
	delay := (250 * time.Millisecond << attempt) + rand.N(250*time.Millisecond)
	if header != "" {
		if seconds, err := strconv.ParseUint(header, 10, 64); err == nil {
			if seconds > 30 {
				return 0, false
			}
			delay = max(delay, time.Duration(seconds)*time.Second)
		} else if until, err := http.ParseTime(header); err == nil {
			delay = max(delay, until.Sub(now))
		} else {
			return 0, false
		}
	}
	return delay, delay <= 30*time.Second
}

func (r reader) page(ctx context.Context, key string, after *string, since string) ([]byte, bool) {
	body, _ := json.Marshal(map[string]any{"query": query, "variables": map[string]any{"after": after, "since": since}})
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return nil, false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", key)
		resp, err := r.client.Do(req)
		var retry string
		if err == nil {
			code := resp.StatusCode
			retry = resp.Header.Get("Retry-After")
			data, readErr := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
			resp.Body.Close()
			if code == http.StatusOK && readErr == nil {
				return data, len(data) <= maxResponse
			}
			if code != http.StatusOK && code != 429 && (code < 500 || code > 599) {
				return nil, false
			}
		}
		delay, ok := retryDelay(retry, time.Now(), attempt)
		if attempt == 2 || !ok || ctx.Err() != nil || !r.wait(ctx, delay) {
			break
		}
	}
	return nil, false
}
