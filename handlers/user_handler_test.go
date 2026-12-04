package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"go-microservice/models"
	"go-microservice/services"
	"go-microservice/storage"

	"github.com/gorilla/mux"
)

func testRouter() *mux.Router {
	r := mux.NewRouter()
	NewUserHandler(services.NewUserService(storage.NewUserStorage(), nil)).Register(r)
	return r
}

func request(t *testing.T, h http.Handler, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: status = %d; want %d; body = %s", method, path, w.Code, status, w.Body)
	}
	return w
}

func decodeResponse[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	if got := w.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q; want application/json", got)
	}
	var got T
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON response %q: %v", w.Body, err)
	}
	return got
}

func TestUserHTTPLifecycle(t *testing.T) {
	r := testRouter()
	if w := request(t, r, "GET", "/api/users", "", 200); strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("empty list = %s; want []", w.Body)
	}
	w := request(t, r, "POST", "/api/users", `{"id":999,"name":" Alice ","email":" alice@example.com "}`, 201)
	u := decodeResponse[models.User](t, w)
	want := models.User{ID: 1, Name: "Alice", Email: "alice@example.com"}
	if u != want || w.Header().Get("Location") != "/api/users/1" {
		t.Fatalf("created user = %+v; Location = %q", u, w.Header().Get("Location"))
	}
	path := fmt.Sprintf("/api/users/%d", u.ID)
	if got := decodeResponse[models.User](t, request(t, r, "GET", path, "", 200)); got != want {
		t.Fatalf("GET = %+v; want %+v", got, want)
	}
	if got := decodeResponse[[]models.User](t, request(t, r, "GET", "/api/users", "", 200)); !reflect.DeepEqual(got, []models.User{want}) {
		t.Fatalf("list = %+v", got)
	}
	want.Name, want.Email = "Bob", "bob@example.com"
	w = request(t, r, "PUT", path, `{"id":999,"name":" Bob ","email":" bob@example.com "}`, 200)
	if got := decodeResponse[models.User](t, w); got != want {
		t.Fatalf("PUT = %+v; want %+v", got, want)
	}
	if got := decodeResponse[models.User](t, request(t, r, "GET", path, "", 200)); got != want {
		t.Fatalf("GET after PUT = %+v; want %+v", got, want)
	}
	w = request(t, r, "DELETE", path, "", 204)
	if w.Body.Len() != 0 {
		t.Fatalf("DELETE 204 returned a body: %s", w.Body)
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		w = request(t, r, method, path, `{"name":"Alice","email":"alice@example.com"}`, 404)
		if got := decodeResponse[map[string]string](t, w); got["error"] != "user not found" {
			t.Fatalf("missing user error = %+v", got)
		}
	}
	request(t, r, "GET", "/api/users", "", 200)
	request(t, r, "PATCH", path, "", 405)
	request(t, r, "GET", "/unknown", "", 404)
}

func TestUserHTTPRejectsInvalidIDs(t *testing.T) {
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		for _, id := range []string{"0", "-1", "abc", "1.5", "9999999999999999999999999"} {
			t.Run(method+"/"+id, func(t *testing.T) {
				w := request(t, testRouter(), method, "/api/users/"+id, `{}`, 400)
				if got := decodeResponse[map[string]string](t, w); got["error"] != "invalid user id" {
					t.Fatalf("invalid ID error = %+v", got)
				}
			})
		}
	}
}

func TestUserHTTPRejectsInvalidBodiesWithoutMutation(t *testing.T) {
	for _, method := range []string{"POST", "PUT"} {
		for _, tt := range []struct{ name, body string }{
			{"empty", ""}, {"malformed", `{"name":`}, {"null", "null"},
			{"array", "[]"}, {"string", `"Alice"`}, {"number", "42"},
			{"unknown field", `{"name":"Alice","email":"alice@example.com","admin":true}`},
			{"wrong field type", `{"name":42,"email":"alice@example.com"}`},
			{"two objects", `{"name":"Alice","email":"alice@example.com"} {}`},
			{"trailing null", `{"name":"Alice","email":"alice@example.com"} null`},
			{"trailing junk", `{"name":"Alice","email":"alice@example.com"} junk`},
			{"missing fields", `{}`}, {"invalid email", `{"name":"Alice","email":"bad"}`},
			{"blank name", `{"name":"  ","email":"alice@example.com"}`},
			{"oversized object", `{"name":"` + strings.Repeat("a", 1<<20) + `","email":"alice@example.com"}`},
			{"oversized trailing whitespace", `{"name":"Alice","email":"alice@example.com"}` + strings.Repeat(" ", 1<<20)},
		} {
			t.Run(method+"/"+tt.name, func(t *testing.T) {
				r := testRouter()
				created := request(t, r, "POST", "/api/users", `{"name":"Original","email":"original@example.com"}`, 201)
				original := decodeResponse[models.User](t, created)
				path := "/api/users"
				if method == "PUT" {
					path += "/1"
				}
				w := request(t, r, method, path, tt.body, 400)
				if got := decodeResponse[map[string]string](t, w); got["error"] == "" {
					t.Fatalf("missing JSON error: %s", w.Body)
				}
				users := decodeResponse[[]models.User](t, request(t, r, "GET", "/api/users", "", 200))
				if !reflect.DeepEqual(users, []models.User{original}) {
					t.Fatalf("invalid request changed users: %+v", users)
				}
			})
		}
	}
}
