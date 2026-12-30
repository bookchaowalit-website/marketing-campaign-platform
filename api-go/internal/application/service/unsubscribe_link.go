package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"os"
	"regexp"
	"strings"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"github.com/google/uuid"
	nethtml "golang.org/x/net/html"
)

// ErrInvalidUnsubscribeLink is the one answer for every bad link, so it cannot
// be used to find out who is on a list.
var ErrInvalidUnsubscribeLink = errors.New("this unsubscribe link is not valid")

// UnsubscribeLinks signs and reads the last part of unsubscribe links. It holds
// the organization, the subscriber and the mail, and does not expire: people
// unsubscribe from old mail too.
type UnsubscribeLinks struct {
	keys [][]byte // the first one signs, all of them are accepted
}

// NewUnsubscribeLinks takes the dedicated key and the sign-in key. Without a
// dedicated key the links are signed with one derived from the sign-in key, and
// changing that one would break the links in mail that was already sent. Links
// from before a dedicated key was set keep working.
func NewUnsubscribeLinks(dedicated, signIn string) (*UnsubscribeLinks, error) {
	links := &UnsubscribeLinks{}
	for _, key := range []string{dedicated, signIn} {
		if key == "" {
			continue
		}
		if err := CheckSigningKey(key); err != nil {
			return nil, fmt.Errorf("unsubscribe links: %w", err)
		}
		// Derived, so that a link can never pass for a sign-in or the other way round.
		links.keys = append(links.keys, macOf([]byte(key), []byte("email-unsubscribe-v1")))
	}
	if len(links.keys) == 0 {
		return nil, errors.New("unsubscribe links: no signing key")
	}
	return links, nil
}

func macOf(key, message []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(message)
	return mac.Sum(nil)
}

// UnsubscribeTarget is what a link stands for.
type UnsubscribeTarget struct{ OrganizationID, SubscriberID, SendID string }

const unsubscribePayload = 3 * 16 // three UUIDs

// Sign turns a target into the last part of its link.
func (l *UnsubscribeLinks) Sign(target UnsubscribeTarget) (string, error) {
	if l == nil || len(l.keys) == 0 {
		return "", domain.ErrNoUnsubscribeLink
	}
	payload := make([]byte, 0, unsubscribePayload+sha256.Size)
	for _, id := range []string{target.OrganizationID, target.SubscriberID, target.SendID} {
		parsed, err := uuid.Parse(id)
		if err != nil {
			return "", fmt.Errorf("%w: %v", domain.ErrNoUnsubscribeLink, err)
		}
		payload = append(payload, parsed[:]...)
	}
	return base64.RawURLEncoding.EncodeToString(append(payload, macOf(l.keys[0], payload)...)), nil
}

// Read checks a signed text and returns what it stands for.
func (l *UnsubscribeLinks) Read(signed string) (UnsubscribeTarget, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(signed)
	if l == nil || err != nil || len(raw) != unsubscribePayload+sha256.Size {
		return UnsubscribeTarget{}, ErrInvalidUnsubscribeLink
	}
	payload, signature := raw[:unsubscribePayload], raw[unsubscribePayload:]
	for _, key := range l.keys {
		if hmac.Equal(signature, macOf(key, payload)) {
			id := func(n int) string { return uuid.UUID(payload[n*16 : (n+1)*16]).String() }
			return UnsubscribeTarget{OrganizationID: id(0), SubscriberID: id(1), SendID: id(2)}, nil
		}
	}
	return UnsubscribeTarget{}, ErrInvalidUnsubscribeLink
}

// publicBase is where recipients reach the application (FRONTEND_URL).
func publicBase() string { return strings.TrimRight(os.Getenv("FRONTEND_URL"), "/") }

// checkPublicBase also refuses what would swallow the path of a link.
func checkPublicBase() error {
	if strings.ContainsAny(publicBase(), "?#") {
		return errors.New("the address must not hold a ? or a #")
	}
	return domain.CheckPublicURL(publicBase())
}

// ready tells whether links can be made at all, before a campaign starts.
func (l *UnsubscribeLinks) ready() error {
	if l == nil || len(l.keys) == 0 {
		return domain.ErrNoUnsubscribeLink
	}
	if err := checkPublicBase(); err != nil {
		return fmt.Errorf("%w: FRONTEND_URL: %v", domain.ErrNoUnsubscribeLink, err)
	}
	return nil
}

// address builds the link of one mail.
func (l *UnsubscribeLinks) address(target UnsubscribeTarget) (string, error) {
	if err := l.ready(); err != nil {
		return "", err
	}
	signed, err := l.Sign(target)
	if err != nil {
		return "", err
	}
	return publicBase() + "/api/go/v1/email/unsubscribe?token=" + signed, nil
}

// UnsubscribePage is the page with the button, for a person who opened the link.
func UnsubscribePage(signed string) string {
	return publicBase() + "/unsubscribe?token=" + signed
}

// withUnsubscribeLink adds the visible link to both versions of a mail. A mail
// where the link would not show is refused.
func withUnsubscribeLink(htmlContent, textContent, link string) (string, string, error) {
	if strings.TrimSpace(htmlContent) == "" && strings.TrimSpace(textContent) == "" {
		return "", "", errors.New("the mail is empty, so it was not sent")
	}
	if strings.TrimSpace(textContent) == "" {
		textContent = plainText(htmlContent)
	}
	if strings.TrimSpace(htmlContent) == "" {
		htmlContent = "<p>" + strings.ReplaceAll(html.EscapeString(strings.TrimSpace(textContent)), "\n", "<br>") + "</p>"
	}
	textContent = strings.TrimSpace(strings.TrimRight(textContent, "\r\n ") + "\n\n--\nUnsubscribe: " + link)

	anchor := `<a href="` + html.EscapeString(link) + `" style="color:#444;text-decoration:underline">Unsubscribe</a>`
	footer := `<p style="margin:24px 0 0;font:14px/1.5 sans-serif;color:#444;text-align:center">You get this mail because you are on our mailing list. ` + anchor + `</p>`
	end := strings.LastIndex(strings.ToLower(htmlContent), "</body>")
	if end < 0 {
		end = len(htmlContent)
	}
	htmlContent = htmlContent[:end] + footer + htmlContent[end:]
	if !showsLink(htmlContent, link) {
		return "", "", fmt.Errorf("%w: something before it in the content is not closed or is hidden", domain.ErrNoUnsubscribeLink)
	}
	return htmlContent, textContent, nil
}

// showsLink reads the mail as a mail program does and tells whether the reader
// sees the link: not in a comment, half a tag, a style block or a hidden part.
func showsLink(content, link string) bool {
	document, err := nethtml.Parse(strings.NewReader(content))
	if err != nil {
		return false
	}
	var visible func(*nethtml.Node) bool
	visible = func(node *nethtml.Node) bool {
		if node.Type == nethtml.ElementNode {
			if node.Data == "template" || node.Data == "head" || node.Data == "svg" || node.Data == "math" {
				return false
			}
			for _, attribute := range node.Attr {
				if attribute.Key == "hidden" || attribute.Key == "style" && hiddenStyle.MatchString(attribute.Val) {
					return false
				}
			}
			for _, attribute := range node.Attr {
				if node.Data == "a" && attribute.Key == "href" && attribute.Val == link {
					return true
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			if visible(child) {
				return true
			}
		}
		return false
	}
	return visible(document)
}

var hiddenStyle = regexp.MustCompile(`(?i)display\s*:\s*none|visibility\s*:\s*hidden|opacity\s*:\s*0\s*(?:;|$)|max-height\s*:\s*0(?:\D|$)`)

// notText matches the parts of a mail that hold no text for the reader.
var notText = regexp.MustCompile(`(?is)<!--.*?-->|<style\b.*?</style\s*>|<script\b.*?</script\s*>|<title\b.*?</title\s*>`)

var (
	lineEnd = regexp.MustCompile(`(?i)<br\s*/?>|</(?:p|div|h[1-6]|li|tr)\s*>`)
	anyTag  = regexp.MustCompile(`<[^>]*>`)
	gaps    = regexp.MustCompile(`\n\s*\n+`)
)

// plainText is a simple text version for a mail that was written in HTML only.
func plainText(content string) string {
	content = lineEnd.ReplaceAllString(notText.ReplaceAllString(content, ""), "\n")
	return strings.TrimSpace(gaps.ReplaceAllString(html.UnescapeString(anyTag.ReplaceAllString(content, "")), "\n\n"))
}
