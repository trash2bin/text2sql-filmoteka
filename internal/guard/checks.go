package guard

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func checkNotEmpty(text string) error {
	if strings.TrimSpace(text) == "" {
		return &Rejection{Code: "empty_question"}
	}
	return nil
}

func (g *Guard) checkLength(text string) error {
	if utf8.RuneCountInString(strings.TrimSpace(text)) > g.limits.MaxRunes {
		return &Rejection{Code: "too_long", Detail: fmt.Sprintf("%d", g.limits.MaxRunes)}
	}
	return nil
}
