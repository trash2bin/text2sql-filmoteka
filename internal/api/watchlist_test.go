package api_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"safe-text2sql/internal/config"
	"safe-text2sql/internal/stand"
)

func TestWatchlistDoor(t *testing.T) {
	refused := get(t, server(t), "/api/watchlist")
	if refused.Code != http.StatusForbidden {
		t.Fatalf("публичный профиль: код = %d, тело %s", refused.Code, refused.Body.String())
	}
	var refusal struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(refused.Body.Bytes(), &refusal); err != nil {
		t.Fatalf("разбор отказа: %v", err)
	}
	if !strings.Contains(refusal.Error, "полном профиле") {
		t.Fatalf("текст отказа = %q", refusal.Error)
	}

	settings := stand.Settings(t)
	settings.AgentRole = config.ProfileFull
	full := stand.New(t, settings, nil, false).Server.Handler()

	recorder := get(t, full, "/api/watchlist")
	if recorder.Code != http.StatusOK {
		t.Fatalf("полный профиль: код = %d, тело %s", recorder.Code, recorder.Body.String())
	}
	var body struct {
		Watchlist []struct {
			User    string `json:"user"`
			FilmID  int    `json:"film_id"`
			Title   string `json:"title"`
			Status  string `json:"status"`
			AddedAt string `json:"added_at"`
		} `json:"watchlist"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if len(body.Watchlist) == 0 {
		t.Fatal("список просмотра пуст")
	}
	for _, item := range body.Watchlist {
		if item.User == "" || item.FilmID < 1 || item.Title == "" || item.Status == "" || item.AddedAt == "" {
			t.Fatalf("неполная строка списка: %+v", item)
		}
	}
}
