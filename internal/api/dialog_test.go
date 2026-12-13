package api_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"safe-text2sql/internal/query"
)

func ask(t *testing.T, handler http.Handler, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/api/ask", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// dialogCookieOf достаёт адрес разговора из ответа: он же лежит в кадре ответа.
func dialogCookieOf(t *testing.T, recorder *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == "dialog" {
			if !cookie.HttpOnly {
				t.Fatal("cookie диалога доступна скриптам страницы")
			}
			if cookie.Value == "" {
				t.Fatal("cookie диалога пуста")
			}
			return cookie
		}
	}
	t.Fatalf("в ответе нет cookie диалога: %v", recorder.Header())
	return nil
}

func answerOfStream(t *testing.T, recorder *httptest.ResponseRecorder) query.Answer {
	t.Helper()
	for _, line := range strings.Split(recorder.Body.String(), "\n") {
		payload, ok := strings.CutPrefix(line, "data: ")
		if !ok {
			continue
		}
		var event query.Event
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			t.Fatalf("кадр не разобран: %v (%s)", err, payload)
		}
		if event.Answer != nil {
			return *event.Answer
		}
	}
	t.Fatalf("поток не закрылся кадром ответа: %s", recorder.Body.String())
	return query.Answer{}
}

func TestAskSetsDialogCookie(t *testing.T) {
	handler := server(t)

	recorder := ask(t, handler, nil, `{"question":"покажи фильмы"}`)
	if recorder.Code != http.StatusOK {
		t.Fatalf("код = %d, тело %s", recorder.Code, recorder.Body.String())
	}
	cookie := dialogCookieOf(t, recorder)
	answer := answerOfStream(t, recorder)
	if answer.DialogID != cookie.Value {
		t.Fatalf("dialog_id = %q, cookie = %q", answer.DialogID, cookie.Value)
	}
}

func TestAskKeepsDialogCookie(t *testing.T) {
	handler := server(t)

	first := ask(t, handler, nil, `{"question":"покажи фильмы"}`)
	cookie := dialogCookieOf(t, first)

	second := ask(t, handler, cookie, `{"question":"а теперь ещё раз"}`)
	kept := dialogCookieOf(t, second)
	if kept.Value != cookie.Value {
		t.Fatalf("dialog = %q, want the same %q", kept.Value, cookie.Value)
	}
	if answer := answerOfStream(t, second); answer.DialogID != cookie.Value {
		t.Fatalf("dialog_id = %q, want %q", answer.DialogID, cookie.Value)
	}
}

func TestNewDialogRotatesCookie(t *testing.T) {
	handler := server(t)

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/api/dialog", nil))
	if recorder.Code != http.StatusCreated {
		t.Fatalf("код = %d, тело %s", recorder.Code, recorder.Body.String())
	}
	var payload struct {
		DialogID string `json:"dialog_id"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	cookie := dialogCookieOf(t, recorder)
	if payload.DialogID != cookie.Value {
		t.Fatalf("dialog_id = %q, cookie = %q", payload.DialogID, cookie.Value)
	}

	again := httptest.NewRecorder()
	handler.ServeHTTP(again, httptest.NewRequest(http.MethodPost, "/api/dialog", nil))
	if next := dialogCookieOf(t, again); next.Value == cookie.Value {
		t.Fatalf("новый диалог получил прежний адрес %q", next.Value)
	}
}

func TestBodyDialogIsIgnored(t *testing.T) {
	handler := server(t)

	recorder := ask(t, handler, nil, `{"question":"покажи фильмы","dialog_id":"чужой-разговор"}`)
	cookie := dialogCookieOf(t, recorder)
	if cookie.Value == "чужой-разговор" {
		t.Fatal("адрес разговора взят из тела запроса")
	}
	if answer := answerOfStream(t, recorder); answer.DialogID == "чужой-разговор" {
		t.Fatal("ответ вернул адрес разговора из тела запроса")
	}
}

func TestDialogAddress(t *testing.T) {
	handler := server(t)

	empty := get(t, handler, "/api/dialog")
	if empty.Code != http.StatusOK {
		t.Fatalf("код = %d, тело %s", empty.Code, empty.Body.String())
	}
	var blank struct {
		DialogID string `json:"dialog_id"`
	}
	if err := json.Unmarshal(empty.Body.Bytes(), &blank); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if blank.DialogID != "" {
		t.Fatalf("без cookie вернулся адрес %q", blank.DialogID)
	}
	if len(empty.Result().Cookies()) != 0 {
		t.Fatal("адрес разговора создан запросом чтения")
	}

	asked := ask(t, handler, nil, `{"question":"покажи фильмы"}`)
	cookie := dialogCookieOf(t, asked)
	request := httptest.NewRequest(http.MethodGet, "/api/dialog", nil)
	request.AddCookie(cookie)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	var payload struct {
		DialogID string `json:"dialog_id"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatalf("разбор ответа: %v", err)
	}
	if payload.DialogID != cookie.Value {
		t.Fatalf("dialog_id = %q, want %q", payload.DialogID, cookie.Value)
	}
}

func TestAuditFiltersByDialog(t *testing.T) {
	handler := server(t)

	recorder := ask(t, handler, nil, `{"question":"покажи фильмы"}`)
	cookie := dialogCookieOf(t, recorder)

	entries := func(query string) []struct {
		DialogID string `json:"dialog_id"`
	} {
		t.Helper()
		response := get(t, handler, "/api/audit"+query)
		if response.Code != http.StatusOK {
			t.Fatalf("журнал: код = %d, тело %s", response.Code, response.Body.String())
		}
		var payload struct {
			Entries []struct {
				DialogID string `json:"dialog_id"`
			} `json:"entries"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
			t.Fatalf("разбор журнала: %v", err)
		}
		return payload.Entries
	}

	own := entries("?dialog=" + cookie.Value)
	if len(own) == 0 {
		t.Fatal("журнал диалога пуст")
	}
	for _, entry := range own {
		if entry.DialogID != cookie.Value {
			t.Fatalf("запись чужого диалога %q в выборке %q", entry.DialogID, cookie.Value)
		}
	}
	if other := entries("?dialog=чужой-разговор"); len(other) != 0 {
		t.Fatalf("выборка чужого диалога вернула %d записей", len(other))
	}
}
