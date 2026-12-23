package server

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// Listing a folder opens it, and on Windows the "folder" can be on somebody
// else's computer, to which Windows then introduces the owner. So another
// website must not be able to have a folder listed through the owner's
// browser, not even without seeing the answer: not before setup, when the
// browser on the PC needs no sign-in, and not afterwards, when it sends the
// owner's along.
func TestTheFolderPickerAnswersOnlyTheProgramsOwnPage(t *testing.T) {
	e := newEnv(t)
	ask := func(route string, c *http.Cookie, path string, headers map[string]string) (int, string) {
		t.Helper()
		w := e.ask("GET", route+"?path="+url.QueryEscape(path), local, pcHost, c, headers, "")
		return w.Code, w.Body.String()
	}
	check := func(route string, c *http.Cookie) {
		t.Helper()
		for who, headers := range map[string]map[string]string{
			"an address typed by hand, or an old browser": nil,
			"a link followed from nowhere":                {"Sec-Fetch-Site": "none"},
			"a picture or a link on another site":         {"Sec-Fetch-Site": "cross-site"},
			"another program's page on this PC":           {"Sec-Fetch-Site": "same-site"},
			"a script on another site":                    {"Sec-Fetch-Site": "cross-site", "Origin": "http://films.example.com"},
			"one that claims the page's mark":             {"X-Requested-With": "localmedia", "Origin": "http://films.example.com"},
			"one with a mark of its own":                  {"X-Requested-With": "XMLHttpRequest"},
		} {
			if code, body := ask(route, c, e.media, headers); code != 403 || strings.Contains(body, "Films") || !strings.Contains(body, "did not come from the Local Media page") {
				t.Errorf("%s, asked by %s: %d %s", route, who, code, body)
			}
		}
		for who, headers := range map[string]map[string]string{
			"the page": {"X-Requested-With": "localmedia"},
			"a page that does not mark its questions": {"Sec-Fetch-Site": "same-origin"},
		} {
			if code, body := ask(route, c, e.media, headers); code != 200 || !strings.Contains(body, "Films") {
				t.Errorf("%s, asked by %s: %d %s", route, who, code, body)
			}
			if code, body := ask(route, c, "", headers); code != 200 || !strings.Contains(body, `"dirs":[{`) {
				t.Errorf("%s, asked by %s where to begin: %d %s", route, who, code, body)
			}
			code, body := ask(route, c, `\\computer.example\share`, headers)
			if code != 400 || !strings.Contains(body, "Only the drives and folders of this PC") || !strings.Contains(body, "drive letter") {
				t.Errorf("%s, asked by %s for a network folder: %d %s", route, who, code, body)
			}
		}
	}
	check("/api/setup/folders", nil)
	check("/api/folders", e.setup())
}
