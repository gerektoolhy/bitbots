package curlcmd

import (
	"strings"
	"testing"
)

const sample = `curl --url 'https://www.soliscloud.com/api/chart/station/day/v2' \
  -H 'accept: application/json, text/plain, */*' \
  -H 'authorization: WEB 2424:example=' \
  -H 'content-md5: abc==' \
  -H 'content-type: application/json;charset=UTF-8' \
  -b 'token=token_example; acw_tc=abc' \
  -H 'device-id: device123' \
  -H 'language: 2' \
  -H 'time: Tue, 22 Dec 2026 19:26:41 GMT' \
  --data-raw '{"id":"1298","money":"EUR","timeZone":2,"time":"2026-12-22","version":1,"localTime":1,"localTimeZone":2,"language":"2"}'`

func TestParseChromeCurl(t *testing.T) {
	req, err := Parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	if req.URL != "https://www.soliscloud.com/api/chart/station/day/v2" {
		t.Fatalf("url = %s", req.URL)
	}
	if req.Method != "POST" {
		t.Fatalf("method = %s", req.Method)
	}
	if req.Cookies != "token=token_example; acw_tc=abc" {
		t.Fatalf("cookies = %s", req.Cookies)
	}
	if req.Headers["device-id"] != "device123" {
		t.Fatalf("device-id = %s", req.Headers["device-id"])
	}
	if !strings.Contains(req.Body, `"id":"1298"`) {
		t.Fatalf("body = %s", req.Body)
	}
}

func TestParseRequiresCookie(t *testing.T) {
	_, err := Parse(`curl --url 'https://example.com' --data-raw '{}'`)
	if err == nil {
		t.Fatal("expected error")
	}
}
