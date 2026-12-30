package service

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
)

// UTM names the source of a visit in the links of a campaign.
type UTM struct {
	Source   string
	Medium   string
	Campaign string
	Content  string
}

const longestUTM = 100

// product_yyyymm_topic, for example coffee-kit_202701_launch
var utmCampaignName = regexp.MustCompile(`^[a-z0-9-]+_[0-9]{4}(0[1-9]|1[0-2])_[a-z0-9][a-z0-9_-]*$`)

// check accepts either no UTM at all or a complete one.
func (u UTM) check() error {
	if u == (UTM{}) {
		return nil
	}
	for _, field := range []struct {
		name, value string
		required    bool
	}{
		{"utm_source", u.Source, true}, {"utm_medium", u.Medium, true}, {"utm_campaign", u.Campaign, true}, {"utm_content", u.Content, false},
	} {
		switch {
		case field.value == "" && field.required:
			return fmt.Errorf("%w: %s is missing (source, medium and campaign belong together)", domain.ErrInvalidCampaign, field.name)
		case utf8.RuneCountInString(field.value) > longestUTM:
			return fmt.Errorf("%w: %s is longer than %d characters", domain.ErrInvalidCampaign, field.name, longestUTM)
		case strings.ToLower(field.value) != field.value:
			return fmt.Errorf("%w: %s must be lower case", domain.ErrInvalidCampaign, field.name)
		case strings.ContainsFunc(field.value, func(r rune) bool { return r == '@' || unicode.IsSpace(r) || !unicode.IsPrint(r) }):
			return fmt.Errorf("%w: %s must not hold spaces or @", domain.ErrInvalidCampaign, field.name)
		}
	}
	if !utmCampaignName.MatchString(u.Campaign) {
		return fmt.Errorf("%w: utm_campaign must look like product_yyyymm_topic", domain.ErrInvalidCampaign)
	}
	return nil
}

// tag adds the UTM fields to a link and leaves the rest of it exactly as it
// was. A field that the link sets itself stays.
func (u UTM) tag(link string) string {
	address, fragment, hasFragment := strings.Cut(link, "#")
	address, query, _ := strings.Cut(address, "?")
	present := map[string]bool{}
	for _, pair := range strings.Split(query, "&") {
		name, _, _ := strings.Cut(pair, "=")
		if decoded, err := url.QueryUnescape(name); err == nil {
			present[strings.ToLower(decoded)] = true
		}
	}
	for _, field := range [][2]string{{"utm_source", u.Source}, {"utm_medium", u.Medium}, {"utm_campaign", u.Campaign}, {"utm_content", u.Content}} {
		if field[1] == "" || present[field[0]] {
			continue
		}
		if query != "" && !strings.HasSuffix(query, "&") {
			query += "&"
		}
		query += field[0] + "=" + url.QueryEscape(field[1])
	}
	if query != "" {
		address += "?" + query
	}
	if hasFragment {
		address += "#" + fragment
	}
	return address
}
