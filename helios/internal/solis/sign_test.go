package solis

import "testing"

func TestSignatureMatchesBrowserCurl(t *testing.T) {
	body := `{"id":"1298491919449454140","money":"EUR","timeZone":2,"time":"2026-12-22","version":1,"localTime":1797967601532,"localTimeZone":2,"language":"2"}`
	md5Header, auth, err := Authorization("POST", body, "Tue, 22 Dec 2026 19:26:41 GMT", "https://www.soliscloud.com/api/chart/station/day/v2")
	if err != nil {
		t.Fatal(err)
	}
	if md5Header != "j/5vED5N57Q4TmqADfZiZw==" {
		t.Fatalf("md5 = %s", md5Header)
	}
	if auth != "WEB 2424:l96EJO8L356GjSY6SDBW9442Yf4=" {
		t.Fatalf("auth = %s", auth)
	}
}

func TestSignPathStripsAPIPrefix(t *testing.T) {
	path, err := SignPath("https://www.soliscloud.com/api/chart/station/day/v2")
	if err != nil {
		t.Fatal(err)
	}
	if path != "/chart/station/day/v2" {
		t.Fatalf("path = %s", path)
	}
}
