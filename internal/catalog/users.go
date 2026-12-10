package catalog

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Список берётся из каталога ролей: ники из таблицы предметной области расширили бы
// границу ради подсказки в интерфейсе (Д14).
const usersQuery = `SELECT rolname FROM pg_catalog.pg_roles WHERE rolname ~ '^viewer_[0-9]+$'`

// Users отдаёт номера ролей пользователей, от чьего имени можно спрашивать.
type Users struct {
	pool *pgxpool.Pool
}

func NewUsers(pool *pgxpool.Pool) (*Users, error) {
	if pool == nil {
		return nil, errors.New("catalog: pool is nil")
	}
	return &Users{pool: pool}, nil
}

func (u *Users) List(ctx context.Context) ([]int, error) {
	rows, err := u.pool.Query(ctx, usersQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	ids := []int{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if id, err := strconv.Atoi(strings.TrimPrefix(name, "viewer_")); err == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Ints(ids)
	return ids, nil
}
