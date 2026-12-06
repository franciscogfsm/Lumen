package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/net/html"
)

// The http tool returns a condensed view of a response instead of its raw body:
// forms, comments, links and visible text for HTML, the raw text for JSON and
// other text, and a marker for binary. A wall of markup is the single largest
// token sink in a probing session while almost none of it drives a finding; the
// interesting parts of an HTML page are its forms, its comments, where it links
// and what it says. HTML is condensed hard (httpHTMLBudget); text formats keep
// their former ceiling just under Capture's spill threshold (httpTextBudget),
// so JSON tool outputs never shrink. body_bytes and body_truncated record what
// was cut; with capture on the full body stays retrievable through the traffic
// tools.
const (
	httpHTMLBudget = 9000
	httpTextBudget = 26000
)

// condenseResponseBody renders one response body for the model. The second
// result reports that text was cut. base resolves the page's relative links.
func condenseResponseBody(ct string, body []byte, base *url.URL) (string, bool) {
	media := strings.ToLower(strings.TrimSpace(ct))
	if i := strings.IndexByte(media, ';'); i >= 0 {
		media = media[:i]
	}
	media = strings.TrimSpace(media)
	switch {
	case strings.Contains(media, "html"):
		return condenseHTML(body, httpHTMLBudget, base)
	case strings.Contains(media, "json"):
		// Compacting is lossless (same data parses out), but a pretty-printed
		// body's indentation and newlines are tokens too; dropping them fits
		// more real content under the budget. Non-JSON bodies pass through.
		return clipText(compactJSON(body), httpTextBudget, "")
	case strings.HasPrefix(media, "text/"),
		strings.Contains(media, "xml"),
		strings.Contains(media, "javascript"):
		return clipText(string(body), httpTextBudget, "")
	default:
		if len(bytes.TrimSpace(body)) == 0 {
			return "", false
		}
		if isTextish(body) {
			return clipText(string(body), httpTextBudget, "")
		}
		return fmt.Sprintf("[binary %s, %d bytes]", media, len(body)), len(body) > 0
	}
}

// compactJSON strips insignificant whitespace from a JSON body; a body that is
// not valid JSON (despite its content-type) is returned unchanged.
func compactJSON(body []byte) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, body); err != nil {
		return string(body)
	}
	return buf.String()
}

// isTextish reports whether a body without a usable content-type is printable
// text: no NUL and no long run of non-printable bytes.
func isTextish(body []byte) bool {
	n := len(body)
	if n > 4096 {
		n = 4096
	}
	nonprint := 0
	for _, b := range body[:n] {
		if b == 0 {
			return false
		}
		if b < 0x09 || (b > 0x0d && b < 0x20) || b == 0x7f {
			nonprint++
			if nonprint*20 > n {
				return false
			}
		}
	}
	return true
}

// clipText cuts s to budget runes (not bytes, so multibyte text stays valid) and
// reports the cut.
func clipText(s string, budget int, note string) (string, bool) {
	r := []rune(s)
	if len(r) <= budget {
		return s, false
	}
	if note == "" {
		note = fmt.Sprintf("…[%d more chars]", len(r)-budget)
	}
	return string(r[:budget]) + note, true
}

// condenseHTML renders an HTML document as its small, finding-relevant parts:
// the title, every form with its inputs, the comments, the links and the
// visible text, in that order and within budget. The second result reports
// that some section was cut.
func condenseHTML(body []byte, budget int, base *url.URL) (string, bool) {
	doc, _ := html.Parse(bytes.NewReader(body)) // a malformed page still condenses from what parsed
	var out strings.Builder
	clipped := false
	put := func(header, s string) {
		if s == "" {
			return
		}
		if out.Len()+len(header)+len(s)+1 > budget {
			clipped = true
			return
		}
		if out.Len() > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(header)
		out.WriteString(s)
	}
	var forms, comments, links, text []string
	var walk func(n *html.Node, inForm, inHead bool, form *strings.Builder)
	walk = func(n *html.Node, inForm, inHead bool, form *strings.Builder) {
		if n == nil {
			return
		}
		switch n.Type {
		case html.ElementNode:
			name := n.Data
			switch name {
			case "script", "style", "noscript", "template", "svg":
				return // their content never reaches the visible page
			case "title":
				if t := nodeText(n); t != "" {
					put("title: ", t)
				}
			case "head":
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, false, true, nil) // head text is metadata, not page content
				}
				return
			case "form":
				var b strings.Builder
				for _, c := range n.Attr {
					switch c.Key {
					case "method", "action":
						s, _ := clipText(c.Val, 200, "…")
						fmt.Fprintf(&b, " %s=%s", c.Key, s)
					}
				}
				for c := n.FirstChild; c != nil; c = c.NextSibling {
					walk(c, true, inHead, &b)
				}
				if b.Len() > 0 {
					forms = append(forms, strings.TrimSpace(b.String()))
				}
				return // inputs were collected; nested forms are not a thing
			case "input", "textarea", "select":
				if inForm && form != nil {
					if s := formControl(name, n); s != "" {
						fmt.Fprintf(form, " %s", s)
					}
				}
			case "a":
				for _, c := range n.Attr {
					if c.Key == "href" && c.Val != "" {
						links = append(links, c.Val)
					}
				}
			}
		case html.CommentNode:
			if s := strings.Join(strings.Fields(n.Data), " "); s != "" {
				comments = append(comments, s)
			}
		case html.TextNode:
			if !inForm && !inHead && n.Data != "" {
				text = append(text, n.Data)
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, inForm, inHead, form)
		}
	}
	walk(doc, false, false, nil)

	const maxForms, maxComments, maxLinks = 8, 10, 30
	for i, f := range forms {
		if i >= maxForms {
			break
		}
		s, cut := clipText(f, 400, "…")
		clipped = clipped || cut || i == maxForms-1 && len(forms) > maxForms
		put("form: ", s)
	}
	var commentLine strings.Builder
	for i, c := range comments {
		if i >= maxComments {
			clipped = true
			break
		}
		if commentLine.Len() > 0 {
			commentLine.WriteString(" | ")
		}
		s, _ := clipText(c, 200, "…")
		commentLine.WriteString(s)
	}
	put("comments: ", commentLine.String())

	seen := map[string]bool{}
	var kept []string
	for _, l := range links {
		if len(kept) >= maxLinks {
			clipped = true
			break
		}
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") ||
			strings.HasPrefix(l, "javascript:") || strings.HasPrefix(l, "mailto:") ||
			strings.HasPrefix(l, "data:") {
			continue
		}
		if base != nil {
			if r, err := base.Parse(l); err == nil {
				r.Fragment = ""
				l = r.String()
			}
		}
		if seen[l] {
			continue
		}
		seen[l] = true
		kept = append(kept, l)
	}
	put("links: ", strings.Join(kept, " "))

	if len(text) > 0 {
		joined := strings.Join(strings.Fields(strings.Join(text, " ")), " ")
		if joined != "" && out.Len() < budget {
			rest := budget - out.Len()
			if rest > 3000 { // the text budget is capped so a huge page cannot push
				rest = 3000 // the structured sections out on the next, similar page
			}
			s, cut := clipText(joined, rest, fmt.Sprintf("…[%d more chars]", len([]rune(joined))))
			clipped = clipped || cut
			put("text: ", s)
		}
	}
	return strings.TrimRight(out.String(), "\n"), clipped
}

// formControl renders one form control as name[type(=value)].
func formControl(tag string, n *html.Node) string {
	var name, typ, val string
	for _, a := range n.Attr {
		switch a.Key {
		case "name":
			name = a.Val
		case "type":
			typ = a.Val
		case "value":
			val = a.Val
		}
	}
	if strings.TrimSpace(name) == "" && tag != "textarea" {
		return "" // unnamed controls (submit buttons without a name) are not parameters
	}
	if typ == "" {
		if tag == "textarea" {
			typ = "textarea"
		} else if tag == "select" {
			typ = "select"
		} else {
			typ = "text"
		}
	}
	s := name + "[" + typ
	if typ == "hidden" && val != "" {
		v, _ := clipText(val, 60, "…")
		s += "=" + v
	}
	if tag == "select" {
		var opts []string
		for c := n.FirstChild; c != nil && len(opts) < 3; c = c.NextSibling {
			if c.Type == html.ElementNode && c.Data == "option" {
				if v := nodeText(c); v != "" {
					opts = append(opts, v)
				}
			}
		}
		if len(opts) > 0 {
			s += "=" + strings.Join(opts, "|")
		}
	}
	return s + "]"
}

// nodeText renders the text content of an element, whitespace-collapsed.
func nodeText(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(c *html.Node) {
		if c == nil {
			return
		}
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
		for k := c.FirstChild; k != nil; k = k.NextSibling {
			walk(k)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// httpInterestingHeaders picks the response headers worth the model's tokens:
// identity (server, powered-by), navigation (location), auth challenges, CORS
// grants, a trimmed CSP and Set-Cookie names. The rest is noise at this layer.
func httpInterestingHeaders(h http.Header) map[string]any {
	out := map[string]any{}
	simple := map[string]string{
		"Content-Type":                     "content_type",
		"Location":                         "location",
		"Server":                           "server",
		"X-Powered-By":                     "x_powered_by",
		"Via":                              "via",
		"WWW-Authenticate":                 "www_authenticate",
		"Access-Control-Allow-Origin":      "cors_allow_origin",
		"Access-Control-Allow-Credentials": "cors_allow_credentials",
	}
	for k, key := range simple {
		if v := strings.TrimSpace(h.Get(k)); v != "" {
			s, _ := clipText(v, 200, "…")
			out[key] = s
		}
	}
	if v := h.Get("Content-Security-Policy"); v != "" {
		s, _ := clipText(v, 200, "…")
		out["content_security_policy"] = s
	}
	var names []string
	seen := map[string]bool{}
	for _, c := range h.Values("Set-Cookie") {
		nv, _, _ := strings.Cut(strings.TrimSpace(c), "=")
		nv = strings.TrimSpace(nv)
		if nv == "" || seen[nv] || len(names) >= 8 {
			continue
		}
		seen[nv] = true
		names = append(names, nv)
	}
	if len(names) > 0 {
		out["set_cookie"] = names
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// redirectHops renders the redirect chain that led to resp, earliest first:
// "<status> <url>" per followed hop. The final status and URL are top-level
// fields, so only the intermediates appear here.
func redirectHops(resp *http.Response) []string {
	var chain []string
	for r := resp.Request; r != nil && r.Response != nil && len(chain) < 8; r = r.Response.Request {
		// r.Response is the response that caused r; its request is the previous hop.
		if prev := r.Response.Request; prev != nil && prev.URL != nil {
			chain = append(chain, fmt.Sprintf("%d %s", r.Response.StatusCode, prev.URL.String()))
		} else {
			break
		}
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	if len(chain) == 0 {
		return nil
	}
	return chain
}
