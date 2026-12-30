package domain

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// CampaignMail is one marketing mail to one person.
type CampaignMail struct {
	To, Name, Subject string
	HTML, Text        string
	// UnsubscribeURL takes the one-click POST of RFC 8058.
	UnsubscribeURL string
}

// ErrNoUnsubscribeLink means the mail would leave without a working way out.
var ErrNoUnsubscribeLink = errors.New("the mail has no working unsubscribe link, so it was not sent")

// MailHeader is one extra header of a mail.
type MailHeader struct{ Name, Value string }

// Headers returns the headers of RFC 8058. Every provider asks for them before
// it sends, so a mail without a usable link stops here.
func (m CampaignMail) Headers() ([]MailHeader, error) {
	if err := CheckPublicURL(m.UnsubscribeURL); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoUnsubscribeLink, err)
	}
	return []MailHeader{
		{"List-Unsubscribe", "<" + m.UnsubscribeURL + ">"},
		{"List-Unsubscribe-Post", "List-Unsubscribe=One-Click"},
	}, nil
}

// CheckPublicURL accepts an https address, and http only on the developer's own machine.
func CheckPublicURL(address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.User != nil || strings.ContainsAny(address, "<>\r\n\t ") {
		return errors.New("not a complete web address")
	}
	host := parsed.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && local) {
		return errors.New("the address must start with https://")
	}
	return nil
}
