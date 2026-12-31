package scrub

import "testing"

func TestCustomer(t *testing.T) {
	looks := map[string]string{
		"personnummer, short":      "Anna 850709-1234 called",
		"personnummer, long":       "id 198507091234",
		"personnummer, plus":       "born 850709+1234",
		"samordningsnummer":        "number 850769-1234",
		"an e-mail address":        "write to anna.svensson@foretag.se",
		"a phone number, +46":      "call +46 70 123 45 67",
		"a phone number, 07x":      "call 070-123 45 67",
		"kund with a value":        "kund: Anna Svensson",
		"customer: with a value":   "customer: Acme AB",
		"personnummer as a word":   "personnummer = unknown",
		"kund without a separator": "kund Anna",
	}
	for name, text := range looks {
		if Customer([]byte(text)) == "" {
			t.Errorf("%s: %q not seen as customer data", name, text)
		}
	}
	clean := map[string]string{
		"a date":             "2026-11-16T10:00:00Z",
		"a long id":          "id 1763300000000",
		"not a date":         "850799-1234",
		"example.com":        "test@example.com",
		"noreply":            "noreply@github.com",
		"github noreply":     "123+user@users.noreply.github.com",
		"own address":        "alice.smith@acme.com",
		"an ssh target":      "user@10.0.0.2",
		"a short number":     "call 0701",
		"the word customers": "customers are happy",
		"plain settings":     "harbor_model = \"sonnet\"\n[hosts.vant]\ntype = \"api\"",
	}
	for name, text := range clean {
		if why := Customer([]byte(text), "Alice.Smith@acme.com"); why != "" {
			t.Errorf("%s: %q seen as %s", name, text, why)
		}
	}
}
