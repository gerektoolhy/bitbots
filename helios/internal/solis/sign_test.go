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

func TestMonthAndYearSignaturesMatchBrowserCurls(t *testing.T) {
	monthBody := `{"id":"1298491919449454140","money":"EUR","timeZone":2,"month":"2026-12","version":1,"localTime":1797970031947,"localTimeZone":2,"language":"2"}`
	md5Header, auth, err := Authorization("POST", monthBody, "Tue, 22 Dec 2026 20:07:11 GMT", "https://www.soliscloud.com/api/chart/station/month")
	if err != nil {
		t.Fatal(err)
	}
	if md5Header != "whbGL9OU8Vi9y4dcQ7Atcw==" || auth != "WEB 2424:483ywEpPBd4PE9DAecmuqWvcyNI=" {
		t.Fatalf("month md5=%s auth=%s", md5Header, auth)
	}

	yearBody := `{"id":"1298491919449454140","money":"EUR","timeZone":2,"year":"2026","version":1,"localTime":1797970055680,"localTimeZone":2,"language":"2"}`
	md5Header, auth, err = Authorization("POST", yearBody, "Tue, 22 Dec 2026 20:07:35 GMT", "https://www.soliscloud.com/api/chart/station/year")
	if err != nil {
		t.Fatal(err)
	}
	if md5Header != "tit7aZO2nobYK4L2v0zopQ==" || auth != "WEB 2424:JzPOZDjm8s8/PySgmPi1DRzUoeE=" {
		t.Fatalf("year md5=%s auth=%s", md5Header, auth)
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
