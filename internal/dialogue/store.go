// Пакет dialogue хранит разговоры в PostgreSQL: диалог переживает сессии и
// перезапуск приложения, история лежит одним значением jsonb.
package dialogue

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/trash2bin/agentygo/core"
	"github.com/trash2bin/agentygo/store"
)

var (
	ErrNotFound = store.ErrNotFound
	ErrOwned    = store.ErrConversationOwned
)

// Conversation диалог с профилем исполнения: профиль нужен приложению, ядру он не виден.
type Conversation struct {
	ID      string
	Owner   string
	Profile string
	Created time.Time
	Updated time.Time
}

// Store обслуживает двери ядра — диалоги и сессии — на пуле роли приложения.
type Store struct {
	pool  *pgxpool.Pool
	limit int
}

// Оценка объёма: один токен примерно четыре байта, точный счёт зависит от провайдера.
const bytesPerToken = 4

func New(pool *pgxpool.Pool, historyTokens int) (*Store, error) {
	if pool == nil {
		return nil, errors.New("dialogue: pool is required")
	}
	if historyTokens < 1 {
		return nil, errors.New("dialogue: history limit must be positive")
	}
	return &Store{pool: pool, limit: historyTokens * bytesPerToken}, nil
}

// NewID отдаёт адрес разговора: он же владелец для ядра и значение cookie.
func NewID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("dialogue: id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// Ensure заводит диалог или отдаёт существующий. Чужой владелец не захватывается.
func (s *Store) Ensure(ctx context.Context, id, owner, profile string) (Conversation, error) {
	if id == "" || owner == "" || profile == "" {
		return Conversation{}, errors.New("dialogue: id, owner and profile are required")
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO dialog.conversation (id, owner, profile) VALUES ($1, $2, $3)
		 ON CONFLICT (id) DO NOTHING`, id, owner, profile)
	if err != nil {
		return Conversation{}, fmt.Errorf("dialogue: create: %w", err)
	}
	conversation, err := s.load(ctx, id)
	if err != nil {
		return Conversation{}, err
	}
	if conversation.Owner != owner {
		return Conversation{}, ErrOwned
	}
	return conversation, nil
}

func (s *Store) load(ctx context.Context, id string) (Conversation, error) {
	var conversation Conversation
	err := s.pool.QueryRow(ctx,
		`SELECT id, owner, profile, created_at, updated_at FROM dialog.conversation WHERE id = $1`, id).
		Scan(&conversation.ID, &conversation.Owner, &conversation.Profile,
			&conversation.Created, &conversation.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, fmt.Errorf("dialogue: load: %w", err)
	}
	return conversation, nil
}

// CreateConversation заводит диалог без профиля: профиль ставит приложение через
// Ensure до старта сессии, а эта дверь нужна ядру только при пустом адресе разговора.
func (s *Store) CreateConversation(ctx context.Context, conversation core.Conversation) error {
	if conversation.ID == "" || conversation.UserID == "" {
		return errors.New("dialogue: conversation id and owner are required")
	}
	_, err := s.pool.Exec(ctx,
		`INSERT INTO dialog.conversation (id, owner, profile) VALUES ($1, $2, '')
		 ON CONFLICT (id) DO NOTHING`, conversation.ID, conversation.UserID)
	if err != nil {
		return fmt.Errorf("dialogue: create: %w", err)
	}
	stored, err := s.load(ctx, conversation.ID)
	if err != nil {
		return err
	}
	if stored.Owner != conversation.UserID {
		return ErrOwned
	}
	return nil
}

func (s *Store) LoadConversation(ctx context.Context, id string) (core.Conversation, error) {
	conversation, err := s.load(ctx, id)
	if err != nil {
		return core.Conversation{}, err
	}
	return core.Conversation{
		ID:                  conversation.ID,
		UserID:              conversation.Owner,
		CreatedAtUnix:       conversation.Created.Unix(),
		UpdatedAtUnixMillis: conversation.Updated.UnixMilli(),
	}, nil
}

func (s *Store) ListConversations(ctx context.Context, owner string) ([]core.Conversation, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, owner, created_at, updated_at FROM dialog.conversation
		 WHERE owner = $1 ORDER BY updated_at DESC, id`, owner)
	if err != nil {
		return nil, fmt.Errorf("dialogue: list: %w", err)
	}
	defer rows.Close()

	listed := []core.Conversation{}
	for rows.Next() {
		var conversation core.Conversation
		var created, updated time.Time
		if err := rows.Scan(&conversation.ID, &conversation.UserID, &created, &updated); err != nil {
			return nil, fmt.Errorf("dialogue: list: %w", err)
		}
		conversation.CreatedAtUnix = created.Unix()
		conversation.UpdatedAtUnixMillis = updated.UnixMilli()
		listed = append(listed, conversation)
	}
	return listed, rows.Err()
}

// фиксирует состояние сессии и дописанные сообщения одной транзакцией.
// Номер не больше сохранённого — повтор или отставший снимок: не пишется ничего а возвращается успех.
func (s *Store) CommitTurn(ctx context.Context, state core.SessionState, messages []core.Message) error {
	if err := state.Validate(); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("dialogue: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var stored int64
	err = tx.QueryRow(ctx, `SELECT commit_seq FROM dialog.session WHERE id = $1 FOR UPDATE`, state.ID).Scan(&stored)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return fmt.Errorf("dialogue: lock session: %w", err)
	case state.CommitSeq <= stored:
		return tx.Commit(ctx)
	}

	encoded, err := json.Marshal(state)
	if err != nil {
		return fmt.Errorf("dialogue: encode state: %w", err)
	}
	if len(messages) > 0 {
		if err := s.appendHistory(ctx, tx, state.ConversationID, messages); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO dialog.session (id, conversation_id, commit_seq, state, updated_at)
		 VALUES ($1, $2, $3, $4, now())
		 ON CONFLICT (id) DO UPDATE
		 SET commit_seq = excluded.commit_seq, state = excluded.state, updated_at = now()`,
		state.ID, state.ConversationID, state.CommitSeq, encoded)
	if err != nil {
		return fmt.Errorf("dialogue: commit state: %w", err)
	}
	return tx.Commit(ctx)
}

func (s *Store) appendHistory(ctx context.Context, tx pgx.Tx, conversationID string, messages []core.Message) error {
	var encoded []byte
	err := tx.QueryRow(ctx,
		`SELECT history FROM dialog.conversation WHERE id = $1 FOR UPDATE`, conversationID).Scan(&encoded)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("dialogue: lock conversation: %w", err)
	}
	history := []core.Message{}
	if len(encoded) > 0 {
		if err := json.Unmarshal(encoded, &history); err != nil {
			return fmt.Errorf("dialogue: decode history: %w", err)
		}
	}
	history = append(history, messages...)
	encodedHistory, err := json.Marshal(history)
	if err != nil {
		return fmt.Errorf("dialogue: encode history: %w", err)
	}
	_, err = tx.Exec(ctx,
		`UPDATE dialog.conversation SET history = $2, updated_at = now() WHERE id = $1`,
		conversationID, encodedHistory)
	if err != nil {
		return fmt.Errorf("dialogue: write history: %w", err)
	}
	return nil
}

func (s *Store) LoadState(ctx context.Context, sessionID string) (core.SessionState, error) {
	var encoded []byte
	err := s.pool.QueryRow(ctx, `SELECT state FROM dialog.session WHERE id = $1`, sessionID).Scan(&encoded)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && len(encoded) == 0) {
		return core.SessionState{}, ErrNotFound
	}
	if err != nil {
		return core.SessionState{}, fmt.Errorf("dialogue: load state: %w", err)
	}
	var state core.SessionState
	if err := json.Unmarshal(encoded, &state); err != nil {
		return core.SessionState{}, fmt.Errorf("dialogue: decode state: %w", err)
	}
	if err := state.Validate(); err != nil {
		return core.SessionState{}, fmt.Errorf("session state %q is not resumable: %w", sessionID, err)
	}
	return state, nil
}

func (s *Store) LoadHistory(ctx context.Context, conversationID string) ([]core.Message, error) {
	var encoded []byte
	err := s.pool.QueryRow(ctx,
		`SELECT history FROM dialog.conversation WHERE id = $1`, conversationID).Scan(&encoded)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dialogue: load history: %w", err)
	}
	if len(encoded) == 0 {
		return nil, nil
	}
	var history []core.Message
	if err := json.Unmarshal(encoded, &history); err != nil {
		return nil, fmt.Errorf("dialogue: decode history: %w", err)
	}
	return history, nil
}

// LoadContext отдаёт то, что уходит модели: хвост истории в пределах предела и без
// записанных прежними версиями системных сообщений. Сырой лог остаётся в истории.
func (s *Store) LoadContext(ctx context.Context, conversationID string) ([]core.Message, error) {
	history, err := s.LoadHistory(ctx, conversationID)
	if err != nil {
		return nil, err
	}
	kept := make([]core.Message, 0, len(history))
	for _, message := range trim(history, s.limit) {
		if message.Role != core.RoleSystem {
			kept = append(kept, message)
		}
	}
	return kept, nil
}

// LatestSession отдаёт последнюю сессию диалога: по ней ядро закрывает паузу,
// оставшуюся от прежнего процесса.
func (s *Store) LatestSession(ctx context.Context, conversationID string) (core.SessionState, error) {
	var id string
	err := s.pool.QueryRow(ctx,
		`SELECT id FROM dialog.session WHERE conversation_id = $1
		 ORDER BY updated_at DESC, commit_seq DESC LIMIT 1`, conversationID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return core.SessionState{}, ErrNotFound
	}
	if err != nil {
		return core.SessionState{}, fmt.Errorf("dialogue: latest session: %w", err)
	}
	return s.LoadState(ctx, id)
}

// trim оставляет хвост истории в пределах объёма: последнее сообщение сохраняется
// всегда, иначе модель осталась бы без нового вопроса.
func trim(messages []core.Message, limit int) []core.Message {
	if limit < 1 {
		return messages
	}
	total := 0
	for i := len(messages) - 1; i >= 0; i-- {
		size := messageSize(messages[i])
		if total+size > limit && i < len(messages)-1 {
			return messages[i+1:]
		}
		total += size
	}
	return messages
}

func messageSize(message core.Message) int {
	encoded, err := json.Marshal(message)
	if err != nil {
		return 0
	}
	return len(encoded)
}
