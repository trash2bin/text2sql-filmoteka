package showcase_test

import (
	"context"
	"errors"
	"testing"

	"safe-text2sql/internal/showcase"
)

func TestWatchlistNeedsFullProfile(t *testing.T) {
	_, err := reader(t).Watchlist(context.Background())
	if !errors.Is(err, showcase.ErrForbidden) {
		t.Fatalf("публичный профиль: ожидалась ErrForbidden, пришло %v", err)
	}
}

func TestFilmCarriesAverageRating(t *testing.T) {
	card, err := reader(t).Film(context.Background(), 1)
	if err != nil {
		t.Fatalf("film: %v", err)
	}
	if card.Film.Rating <= 0 {
		t.Fatalf("средняя оценка не пришла: %+v", card.Film)
	}
}
