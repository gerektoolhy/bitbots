package solis

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Frontend signing material used by the SolisCloud web app.
const (
	signKeyID  = "2424"
	signSecret = "5704383536604a8bb94c83ebc059aa8c"
)

func ContentMD5(body string) string {
	sum := md5.Sum([]byte(body))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func HTTPDate(t time.Time) string {
	return t.UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT")
}

func SignPath(rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	path := u.Path
	if strings.HasPrefix(path, "/api/") {
		path = strings.TrimPrefix(path, "/api")
	}
	if path == "" {
		return "", fmt.Errorf("empty request path")
	}
	return path, nil
}

func Authorization(method, body, date, rawURL string) (md5Header, authHeader string, err error) {
	path, err := SignPath(rawURL)
	if err != nil {
		return "", "", err
	}
	md5Header = ContentMD5(body)
	payload := strings.ToUpper(method) + "\n" + md5Header + "\n" + "application/json" + "\n" + date + "\n" + path
	mac := hmac.New(sha1.New, []byte(signSecret))
	_, _ = mac.Write([]byte(payload))
	sig := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return md5Header, "WEB " + signKeyID + ":" + sig, nil
}
