package magister_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sheikh566/magister/content"
	httpcourse "github.com/sheikh566/magister/internal/course"
	"github.com/sheikh566/magister/internal/magister"
)

const localURL = "http://127.0.0.1:8787"

func TestWebRoutesRender(t *testing.T) {
	t.Parallel()

	registry := magister.NewRegistry(httpcourse.HTTPServerCourse())
	store := magister.NewStore(t.TempDir())
	if err := store.SaveRunner("http-server", magister.RunnerConfig{
		Command:        "go run server.go",
		Host:           "127.0.0.1",
		Port:           8080,
		StartupTimeout: 5 * time.Second,
		RequestTimeout: 2 * time.Second,
	}); err != nil {
		t.Fatalf("save runner: %v", err)
	}
	if err := store.RecordResult(magister.LessonResult{
		CourseID:   "http-server",
		LessonID:   "http-01",
		Status:     magister.StatusPassed,
		Output:     "[http-01] Return a Minimal HTTP Response\nPASSED",
		StartedAt:  time.Now(),
		FinishedAt: time.Now(),
		Duration:   250 * time.Millisecond,
	}); err != nil {
		t.Fatalf("record result: %v", err)
	}

	app := magister.NewWebApp(registry, store)
	handler := app.Handler()

	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/", want: "Magister"},
		{path: "/courses/http-server", want: "Build Your Own HTTP Server"},
		{path: "/courses/http-server/lessons/http-01", want: "Return a Minimal HTTP Response"},
		// The lesson text is embedded, so it renders whatever the working directory.
		{path: "/courses/http-server/lessons/http-01", want: "Your First HTTP Conversation"},
		{path: "/static/styles.css", want: ":root {"},
	} {
		req := httptest.NewRequest(http.MethodGet, localURL+tc.path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("unexpected status for %s: %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, tc.want) {
			t.Fatalf("expected %q in %s body", tc.want, tc.path)
		}
	}
}

func TestEveryLessonHasText(t *testing.T) {
	t.Parallel()

	for _, course := range []magister.Course{httpcourse.HTTPServerCourse(), httpcourse.DNSServerCourse()} {
		for _, lesson := range course.Lessons {
			if _, ok := content.Lesson(course.ID, lesson.ID); !ok {
				t.Errorf("no lesson text embedded for %s/%s", course.ID, lesson.ID)
			}
		}
	}
}

func TestWebRejectsRequestsFromOtherSites(t *testing.T) {
	t.Parallel()

	registry := magister.NewRegistry(httpcourse.HTTPServerCourse())
	store := magister.NewStore(t.TempDir())
	handler := magister.NewWebApp(registry, store).Handler()

	post := func(target, origin string) int {
		form := url.Values{"command": {"touch pwned.txt"}}
		req := httptest.NewRequest(http.MethodPost, target+"/courses/http-server/config", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec.Code
	}
	savedCommand := func() string {
		state, err := store.Read()
		if err != nil {
			t.Fatalf("read state: %v", err)
		}
		return state.Courses["http-server"].Runner.Command
	}

	// A form on another site posting to the local server.
	if code := post(localURL, "https://evil.example"); code != http.StatusForbidden {
		t.Errorf("cross-origin POST: got status %d want %d", code, http.StatusForbidden)
	}
	// DNS rebinding: the attacker's own domain resolves to 127.0.0.1, so the
	// request is same-origin but addressed to a foreign host name.
	if code := post("http://evil.example:8787", "http://evil.example:8787"); code != http.StatusForbidden {
		t.Errorf("POST to a foreign host name: got status %d want %d", code, http.StatusForbidden)
	}
	req := httptest.NewRequest(http.MethodGet, "http://evil.example:8787/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("GET on a foreign host name: got status %d want %d", rec.Code, http.StatusForbidden)
	}
	if got := savedCommand(); got != "" {
		t.Fatalf("rejected requests saved a command: %q", got)
	}

	// The UI's own form, and the same form reached through localhost or IPv6.
	for _, target := range []string{localURL, "http://localhost:8787", "http://[::1]:8787"} {
		if code := post(target, target); code != http.StatusSeeOther {
			t.Errorf("same-origin POST to %s: got status %d want %d", target, code, http.StatusSeeOther)
		}
	}
	if got := savedCommand(); got != "touch pwned.txt" {
		t.Fatalf("same-origin POST did not save the command: got %q", got)
	}
}
