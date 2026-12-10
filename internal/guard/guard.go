// Пакет guard это политика ввода для ядра: проверки складываются в Validate,
// новая политика добавляется своей функцией и строкой в списке.
package guard

import (
	"errors"
)

var ErrRejected = errors.New("input rejected")

// Код и деталь для журнала; вопрос отклоняется до обращения к модели, поэтому
// её текст здесь не нужен.
type Rejection struct {
	Code   string
	Detail string
}

func (r *Rejection) Error() string {
	if r.Detail == "" {
		return "input rejected: " + r.Code
	}
	return "input rejected: " + r.Code + ": " + r.Detail
}

func (r *Rejection) Unwrap() error { return ErrRejected }

type Limits struct {
	MaxRunes int
}

type Guard struct {
	limits Limits
}

func New(limits Limits) (*Guard, error) {
	if limits.MaxRunes < 1 {
		return nil, errors.New("guard: MaxRunes must be positive")
	}
	return &Guard{limits: limits}, nil
}

func (g *Guard) Validate(text string) error {
	if err := checkNotEmpty(text); err != nil {
		return err
	}
	return g.checkLength(text)
}
