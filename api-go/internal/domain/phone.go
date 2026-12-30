package domain

import (
	"regexp"
	"strings"
)

var (
	phoneMarks = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "")
	phone      = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)
)

// PhoneNumber returns the one international way to write a number (E.164). Without
// it one phone could be on a list twice, and stopping one would leave the other.
func PhoneNumber(written string) (string, bool) {
	number := phoneMarks.Replace(written)
	return number, phone.MatchString(number)
}
