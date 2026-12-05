package webapp

import (
	"net/http"
	"testing"
)

func TestCompanyResearchClientAllowsRedirects(t *testing.T) {
	for _, test := range []struct {
		name string
		url  string
		via  []string
		want string
	}{
		{
			name: "HTTP to HTTPS",
			url:  "https://company.example/about?lang=en#team",
			via:  []string{"http://company.example/about?lang=en"},
			want: "https://company.example/about?lang=en",
		},
		{
			name: "HTTPS to HTTPS on another hostname",
			url:  "https://www.company.example/products%2Ftools?q=one%2Btwo#team%2Fpeople",
			via:  []string{"https://company.example/products"},
			want: "https://www.company.example/products%2Ftools?q=one%2Btwo",
		},
		{
			name: "third redirect",
			url:  "https://www.company.example/about",
			via: []string{
				"http://company.example",
				"https://company.example",
				"https://www.company.example",
			},
			want: "https://www.company.example/about",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			client := newCompanyResearchClient(companyResearchDialer{})
			if client.CheckRedirect == nil {
				t.Fatal("company research client has no redirect policy")
			}
			var via []*http.Request
			for _, rawURL := range test.via {
				previous, err := http.NewRequest(http.MethodGet, rawURL, nil)
				if err != nil {
					t.Fatal(err)
				}
				via = append(via, previous)
			}
			req, err := http.NewRequest(http.MethodGet, test.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := client.CheckRedirect(req, via); err != nil {
				t.Fatalf("allowed redirect was rejected: %v", err)
			}
			if req.URL.String() != test.want {
				t.Fatalf("unexpected redirect URL: got %q, want %q", req.URL.String(), test.want)
			}
			if req.URL.Fragment != "" || req.URL.RawFragment != "" {
				t.Fatal("redirect URL retained a fragment")
			}
		})
	}
}
