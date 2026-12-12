// Package gmail sends one message through the Gmail API's users.messages.send
// JSON form, streaming the message into the request body as it is read.
package gmail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/mgreenly/notify/internal/diag"
	"github.com/mgreenly/notify/internal/oauth"
)

// chunk is how much of the message is read at a time.
const chunk = 32 << 10

// errDone ends the body writer once the request is over.
var errDone = errors.New("the request is over")

// Send posts message to endpoint as {"raw": "<base64url message>"}, bearing
// accessToken.
func Send(ctx context.Context, c *http.Client, endpoint, accessToken string, message io.Reader) error {
	pr, pw := io.Pipe()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, pr)
	if err != nil {
		return unreachable(endpoint, err)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Content-Type", "application/json")

	var readErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		readErr = writeBody(pw, message)
	}()

	err = send(c, endpoint, req)
	_ = pr.CloseWithError(errDone)
	<-done
	if readErr != nil {
		return fmt.Errorf("cannot read the message: %w", readErr)
	}
	return err
}

// writeBody writes the JSON body to pw. A failure reading message aborts the
// body and is returned; a failure writing to pw only ends it.
func writeBody(pw *io.PipeWriter, message io.Reader) error {
	enc := base64.NewEncoder(base64.URLEncoding, pw)
	if _, err := io.WriteString(pw, `{"raw":"`); err != nil {
		_ = pw.CloseWithError(err)
		return nil
	}
	buf := make([]byte, chunk)
	for {
		n, rerr := message.Read(buf)
		if n > 0 {
			if _, err := enc.Write(buf[:n]); err != nil {
				_ = pw.CloseWithError(err)
				return nil
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = pw.CloseWithError(rerr)
			return rerr
		}
	}
	if err := enc.Close(); err != nil {
		_ = pw.CloseWithError(err)
		return nil
	}
	if _, err := io.WriteString(pw, `"}`); err != nil {
		_ = pw.CloseWithError(err)
		return nil
	}
	_ = pw.Close()
	return nil
}

// send makes the request and reads its answer.
func send(c *http.Client, endpoint string, req *http.Request) error {
	resp, err := c.Do(req)
	if err != nil {
		return unreachable(endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var head diag.Head
		if _, err := io.Copy(&head, io.LimitReader(resp.Body, diag.MaxQuoteBytes)); err != nil {
			return unreachable(endpoint, err)
		}
		return &diag.Error{
			Summary: fmt.Sprintf("Gmail refused the message: HTTP %d", resp.StatusCode),
			Detail:  head.String(),
			Quoted:  true,
		}
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(resp.Body, oauth.MaxResponseBytes)); err != nil {
		return unreachable(endpoint, err)
	}
	return nil
}

// unreachable returns the failure to reach endpoint, with err's text as
// detail, less the method and URL a *url.Error adds.
func unreachable(endpoint string, err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return &diag.Error{Summary: "cannot reach " + endpoint, Detail: err.Error()}
}
