package posterurl

import "testing"

func TestParsePlain(t *testing.T) {
	src := Parse(" https://img.example.com/a.jpg ")
	if src.URL != "https://img.example.com/a.jpg" {
		t.Fatalf("URL = %q", src.URL)
	}
	if len(src.Headers) != 0 || src.FallbackURL != "" {
		t.Fatalf("unexpected headers=%v fallback=%q", src.Headers, src.FallbackURL)
	}
}

func TestParseHeaderSuffix(t *testing.T) {
	src := Parse("https://img.example.com/a.jpg@Referer=https://site.example/@User-Agent=Mozilla/5.0 (X)@Cookie=k=v; c=1")
	if src.URL != "https://img.example.com/a.jpg" {
		t.Fatalf("URL = %q", src.URL)
	}
	if src.Headers["Referer"] != "https://site.example/" {
		t.Fatalf("Referer = %q", src.Headers["Referer"])
	}
	if src.Headers["User-Agent"] != "Mozilla/5.0 (X)" {
		t.Fatalf("User-Agent = %q", src.Headers["User-Agent"])
	}
	if src.Headers["Cookie"] != "k=v; c=1" {
		t.Fatalf("Cookie = %q", src.Headers["Cookie"])
	}
	if src.FallbackURL != "" {
		t.Fatalf("FallbackURL = %q", src.FallbackURL)
	}
}

func TestParseHeadersJSON(t *testing.T) {
	src := Parse(`https://img.example.com/a.jpg@Headers={"referer":"https://site.example/","ua":"Custom UA"}`)
	if src.URL != "https://img.example.com/a.jpg" {
		t.Fatalf("URL = %q", src.URL)
	}
	if src.Headers["Referer"] != "https://site.example/" {
		t.Fatalf("Referer = %q", src.Headers["Referer"])
	}
	if src.Headers["User-Agent"] != "Custom UA" {
		t.Fatalf("User-Agent = %q", src.Headers["User-Agent"])
	}
}

func TestParseRelayFallback(t *testing.T) {
	src := Parse("https://relay.example.com/db.php?url=https%3A%2F%2Fimg.example.com%2Fa.jpg")
	if src.URL != "https://relay.example.com/db.php?url=https%3A%2F%2Fimg.example.com%2Fa.jpg" {
		t.Fatalf("URL = %q", src.URL)
	}
	if src.FallbackURL != "https://img.example.com/a.jpg" {
		t.Fatalf("FallbackURL = %q", src.FallbackURL)
	}
}

func TestParseRelayWithSuffix(t *testing.T) {
	src := Parse("https://relay.example.com/db.php?url=https://img.example.com/a.jpg@Referer=https://site.example/")
	if src.URL != "https://relay.example.com/db.php?url=https://img.example.com/a.jpg" {
		t.Fatalf("URL = %q", src.URL)
	}
	if src.FallbackURL != "https://img.example.com/a.jpg" {
		t.Fatalf("FallbackURL = %q", src.FallbackURL)
	}
	if src.Headers["Referer"] != "https://site.example/" {
		t.Fatalf("Referer = %q", src.Headers["Referer"])
	}
}

func TestSplitSuffixKeepsUserInfo(t *testing.T) {
	urlPart, suffix := SplitSuffix("https://user@host.example/a.jpg")
	if urlPart != "https://user@host.example/a.jpg" || suffix != "" {
		t.Fatalf("urlPart=%q suffix=%q", urlPart, suffix)
	}
}
