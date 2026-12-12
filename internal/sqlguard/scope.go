package sqlguard

import (
	"strings"

	pg_query "github.com/pganalyze/pg_query_go/v6"
)

// Кадр видимости одного блока: отношения из FROM, тела CTE и псевдонимы списка
// выборки.
type frame struct {
	relations map[string]map[string]bool
	aliases   map[string]bool
	fromWith  bool
}

// Стек кадров от внешнего блока к внутреннему. Поиск идёт от внутреннего, поэтому
// псевдоним в FROM заслоняет CTE, а CTE заслоняет отношение.
type scope struct {
	frames []frame
}

func (s scope) push(next frame) scope {
	frames := make([]frame, len(s.frames), len(s.frames)+1)
	copy(frames, s.frames)
	return scope{frames: append(frames, next)}
}

// Псевдонимы списка выборки дописываются в уже открытый кадр: колонки результата
// считаются по кадру с FROM, иначе звёздочка не раскроется.
func (s scope) withAliases(aliases map[string]bool) scope {
	if len(s.frames) == 0 {
		return s
	}
	frames := make([]frame, len(s.frames))
	copy(frames, s.frames)
	frames[len(frames)-1].aliases = aliases
	return scope{frames: frames}
}

// Кадр WITH хранит имена CTE, а не отношения блока: колонка CTE видна только там,
// где CTE указан во FROM, иначе имя CTE подменяет отношение, которого в блоке нет.
func (s scope) relation(name string) (map[string]bool, bool) {
	for index := len(s.frames) - 1; index >= 0; index-- {
		if s.frames[index].fromWith {
			continue
		}
		if columns, ok := s.frames[index].relations[name]; ok {
			return columns, true
		}
	}
	return nil, false
}

// Имя без схемы ищется только среди CTE: отношение обязано быть квалифицировано.
func (s scope) cte(name string) (map[string]bool, bool) {
	for index := len(s.frames) - 1; index >= 0; index-- {
		if !s.frames[index].fromWith {
			continue
		}
		if columns, ok := s.frames[index].relations[name]; ok {
			return columns, true
		}
	}
	return nil, false
}

// Колонка без квалификации ищется по всем кадрам: так работает корреляция.
func (s scope) hasColumn(column string) bool {
	for index := len(s.frames) - 1; index >= 0; index-- {
		if s.frames[index].fromWith {
			continue
		}
		if s.frames[index].aliases[column] {
			return true
		}
		for _, columns := range s.frames[index].relations {
			if columns[column] {
				return true
			}
		}
	}
	return false
}

func (s scope) visibleColumns() map[string]bool {
	visible := map[string]bool{}
	for _, current := range s.frames {
		if current.fromWith {
			continue
		}
		for _, columns := range current.relations {
			for column := range columns {
				visible[column] = true
			}
		}
	}
	return visible
}

func resolveColumn(ref *pg_query.ColumnRef, block scope) error {
	parts := make([]string, 0, len(ref.Fields))
	star := false
	for _, field := range ref.Fields {
		switch {
		case field.GetString_() != nil:
			parts = append(parts, field.GetString_().Sval)
		case field.GetAStar() != nil:
			star = true
		default:
			return &Error{Kind: ErrColumn, Detail: "name part is not a string"}
		}
	}
	if star {
		return resolveStar(parts, block)
	}
	name := strings.Join(parts, ".")
	switch len(parts) {
	case 1:
		if !block.hasColumn(parts[0]) {
			return &Error{Kind: ErrColumn, Detail: name}
		}
	case 2:
		columns, ok := block.relation(parts[0])
		if !ok || !columns[parts[1]] {
			return &Error{Kind: ErrColumn, Detail: name}
		}
	case 3:
		if parts[0] != "api" {
			return &Error{Kind: ErrColumn, Detail: name}
		}
		columns, ok := block.relation(parts[1])
		if !ok || !columns[parts[2]] {
			return &Error{Kind: ErrColumn, Detail: name}
		}
	default:
		return &Error{Kind: ErrColumn, Detail: name}
	}
	return nil
}

// Звёздочка раскрывается в колонки представления, поэтому имя перед ней обязано
// быть в области FROM: иначе сверка колонок обходится через `чужое.*`.
func resolveStar(qualifier []string, block scope) error {
	switch len(qualifier) {
	case 0:
		return nil
	case 1:
		if _, ok := block.relation(qualifier[0]); !ok {
			return &Error{Kind: ErrColumn, Detail: qualifier[0] + ".*"}
		}
		return nil
	case 2:
		if _, ok := block.relation(qualifier[1]); qualifier[0] == "api" && ok {
			return nil
		}
		return &Error{Kind: ErrColumn, Detail: strings.Join(qualifier, ".") + ".*"}
	default:
		return &Error{Kind: ErrColumn, Detail: strings.Join(qualifier, ".") + ".*"}
	}
}
