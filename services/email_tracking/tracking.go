package email_tracking

import (
	"bttb/models"
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"strings"

	xhtml "golang.org/x/net/html"
)

// EmailSendIDHeader is the custom header on outbound tracked emails (SES/SMTP).
// Platform-agnostic name shared across deployments (e.g. BTTB, RS).
const EmailSendIDHeader = "X-Email-Send-Id"

type LinkRecord struct {
	LinkID int
	URL    string
}

type Options struct {
	ExcludePrefixes []string
	ExcludeContains []string
}

func WrapURL(baseURL string, token string, linkID int) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return fmt.Sprintf("%s/p/c/%s/%d", base, url.PathEscape(strings.TrimSpace(token)), linkID)
}

func OpenPixelURL(baseURL string, token string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	return fmt.Sprintf("%s/p/o/%s", base, url.PathEscape(strings.TrimSpace(token)))
}

func InjectTracking(htmlStr string, token string, baseURL string, opts Options) (string, []LinkRecord, error) {
	doc, err := xhtml.Parse(strings.NewReader(htmlStr))
	if err != nil {
		return "", nil, err
	}

	records := make([]LinkRecord, 0)
	nextLinkID := 1
	var walk func(*xhtml.Node)
	walk = func(node *xhtml.Node) {
		if node.Type == xhtml.ElementNode && node.Data == "a" {
			for idx := range node.Attr {
				attr := &node.Attr[idx]
				if strings.ToLower(attr.Key) != "href" {
					continue
				}
				href := strings.TrimSpace(attr.Val)
				if href == "" || shouldExclude(href, opts) {
					continue
				}
				records = append(records, LinkRecord{LinkID: nextLinkID, URL: href})
				attr.Val = WrapURL(baseURL, token, nextLinkID)
				nextLinkID++
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(doc)

	body := findElement(doc, "body")
	if body != nil {
		pixel := &xhtml.Node{
			Type: xhtml.ElementNode,
			Data: "img",
			Attr: []xhtml.Attribute{
				{Key: "src", Val: OpenPixelURL(baseURL, token)},
				{Key: "width", Val: "1"},
				{Key: "height", Val: "1"},
				{Key: "alt", Val: ""},
				{Key: "style", Val: "display:block;"},
			},
		}
		body.AppendChild(pixel)
	}

	var buf bytes.Buffer
	if err := xhtml.Render(&buf, doc); err != nil {
		return "", nil, err
	}
	return strings.TrimSpace(buf.String()), records, nil
}

// LinkParts holds a decomposed link: clean destination URL, auth flag, and
// optional magic-link hash. For non-auth links all fields except URL are zero.
type LinkParts struct {
	URL    string
	IsAuth bool
	Hash   string
}

const magicLinkPathSuffix = "/auth/magic-link"

// DecomposeMagicLink inspects rawURL and, if it matches the magic-link pattern
// ({base}/auth/magic-link?hash=…&redirect=…), returns the redirect path as URL,
// the hash, and IsAuth=true. Regular URLs are returned unchanged.
func DecomposeMagicLink(rawURL string) LinkParts {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return LinkParts{URL: rawURL}
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return LinkParts{URL: rawURL}
	}
	if !strings.HasSuffix(u.Path, magicLinkPathSuffix) {
		return LinkParts{URL: rawURL}
	}
	hash := u.Query().Get("hash")
	if hash == "" {
		return LinkParts{URL: rawURL}
	}
	redirect := u.Query().Get("redirect")
	if redirect == "" {
		redirect = "/"
	}
	return LinkParts{
		URL:    redirect,
		IsAuth: true,
		Hash:   hash,
	}
}

func PersistLinks(ctx context.Context, tx *sql.Tx, emailSendID int64, token string, emailID string, links []LinkRecord) error {
	modelLinks := make([]models.EmailSendLink, 0, len(links))
	for _, link := range links {
		parts := DecomposeMagicLink(link.URL)
		modelLinks = append(modelLinks, models.EmailSendLink{
			LinkID: link.LinkID,
			URL:    parts.URL,
			IsAuth: parts.IsAuth,
			Hash:   parts.Hash,
		})
	}
	return models.PersistEmailTrackingLinksTx(ctx, tx, emailSendID, token, emailID, modelLinks)
}

func shouldExclude(href string, opts Options) bool {
	value := strings.TrimSpace(href)
	if value == "" {
		return true
	}
	for _, prefix := range opts.ExcludePrefixes {
		prefix = strings.TrimSpace(prefix)
		if prefix != "" && strings.HasPrefix(strings.ToLower(value), strings.ToLower(prefix)) {
			return true
		}
	}
	for _, part := range opts.ExcludeContains {
		part = strings.TrimSpace(part)
		if part != "" && strings.Contains(strings.ToLower(value), strings.ToLower(part)) {
			return true
		}
	}
	return false
}

func findElement(node *xhtml.Node, tag string) *xhtml.Node {
	if node == nil {
		return nil
	}
	if node.Type == xhtml.ElementNode && node.Data == tag {
		return node
	}
	for child := node.FirstChild; child != nil; child = child.NextSibling {
		if found := findElement(child, tag); found != nil {
			return found
		}
	}
	return nil
}

func RenderNode(node *xhtml.Node) (string, error) {
	var buf bytes.Buffer
	if err := xhtml.Render(&buf, node); err != nil && err != io.EOF {
		return "", err
	}
	return buf.String(), nil
}
