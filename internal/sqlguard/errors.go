package sqlguard

import "errors"

var (
	ErrParse     = errors.New("sql could not be parsed")
	ErrNotSelect = errors.New("only one SELECT is allowed")
	ErrNode      = errors.New("construct is not allowed")
	ErrRelation  = errors.New("relation is not allowed")
	ErrColumn    = errors.New("column is not allowed")
	ErrFunction  = errors.New("function is not allowed")
	ErrOperator  = errors.New("operator is not allowed")
	ErrType      = errors.New("type is not allowed")
)

// Причина для аудита. Модель получает текст ошибки, пользователь единый отказ,
// поэтому деталь это имя объекта или короткая системная фраза.
type Error struct {
	Kind   error
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Kind.Error()
	}
	return e.Kind.Error() + ": " + e.Detail
}

func (e *Error) Unwrap() error { return e.Kind }
