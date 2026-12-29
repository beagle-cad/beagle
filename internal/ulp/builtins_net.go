package ulp

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// The network functions: netget and netpost store what an HTTP(S) request
// returns in a variable like fileread does; neterror tells why the last
// one failed.

const netErrorKey = "ulp.neterror"

func init() {
	Register("neterror", func(c *CallCtx) (Value, error) {
		s, _ := c.In.Data[netErrorKey].(string)
		return Str(s), nil
	})
	Register("netget", func(c *CallCtx) (Value, error) {
		return netCall(c, false)
	})
	Register("netpost", func(c *CallCtx) (Value, error) {
		return netCall(c, true)
	})
}

// netCall is netget(dest, url[, timeout]) and netpost(dest, url, data[,
// timeout[, content_type]]). The timeout (20 seconds by default) limits
// the whole request here; Eagle limits the time without network activity.
// FTP URLs aren't supported.
func netCall(c *CallCtx, post bool) (Value, error) {
	r, err := c.Ref(0)
	if err != nil {
		return Int(-1), err
	}
	url, err := argStr(c, 1)
	if err != nil {
		return Int(-1), err
	}
	next := 2
	data := ""
	if post {
		if data, err = argStr(c, 2); err != nil {
			return Int(-1), err
		}
		next = 3
	}
	timeout := int64(20)
	if c.N() > next {
		if timeout, err = argInt(c, next); err != nil {
			return Int(-1), err
		}
		if timeout <= 0 {
			timeout = 20
		}
	}
	contentType := "text/html; charset=utf-8"
	if post && c.N() > next+1 {
		if contentType, err = argStr(c, next+1); err != nil {
			return Int(-1), err
		}
	}
	c.In.Data[netErrorKey] = ""
	fail := func(format string, a ...any) (Value, error) {
		c.In.Data[netErrorKey] = fmt.Sprintf(format, a...)
		return Int(-1), nil
	}
	lower := strings.ToLower(url)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return fail("unsupported protocol in URL '%s'", url)
	}
	var req *http.Request
	if post {
		req, err = http.NewRequest(http.MethodPost, url, strings.NewReader(data))
		if req != nil {
			req.Header.Set("Content-Type", contentType)
		}
	} else {
		req, err = http.NewRequest(http.MethodGet, url, nil)
	}
	if err != nil {
		return fail("%v", err)
	}
	client := &http.Client{Timeout: time.Duration(timeout) * time.Second}
	// Stopping the program cancels the request.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-c.In.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		return fail("%v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fail("%v", err)
	}
	if resp.StatusCode >= 400 {
		return fail("%s", resp.Status)
	}
	return storeData(r, body)
}
