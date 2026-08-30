package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func useGitHubHookServer(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handler)
	oldBase := githubAPIBase
	githubAPIBase = server.URL
	t.Cleanup(func() {
		githubAPIBase = oldBase
		server.Close()
	})
}

func TestGitHubHookClientContract(t *testing.T) {
	pemBytes, _ := generateTestRSAKeyPEM(t)
	t.Setenv("GITHUB_APP_ID", "424242")
	t.Setenv("GITHUB_APP_PRIVATE_KEY", string(pemBytes))
	const repositoryID int64 = 1234
	var tokenRequests, revokes int
	hookMethods := []string{}
	desired := githubRepositoryHook{
		Active: true,
		Events: []string{"pull_request_review"},
		Config: map[string]string{"url": "https://cb/x", "content_type": "json", "insecure_ssl": "0", "secret": "s"},
	}
	useGitHubHookServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/vnd.github+json" ||
			r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
			t.Errorf("missing GitHub headers: %v", r.Header)
		}
		switch r.URL.Path {
		case "/app/installations/77/access_tokens":
			tokenRequests++
			if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") ||
				r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("token request = %s headers %v", r.Method, r.Header)
			}
			var body struct {
				RepositoryIDs []int64           `json:"repository_ids"`
				Permissions   map[string]string `json:"permissions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(body.RepositoryIDs, []int64{repositoryID}) ||
				!reflect.DeepEqual(body.Permissions, map[string]string{"metadata": "read", "repository_hooks": "write"}) {
				t.Errorf("token scope = %+v", body)
			}
			writeJSON(w, http.StatusCreated, json.RawMessage(`{"token":"installation-secret","permissions":{"metadata":"read"}}`))
		case "/repos/acme/original":
			if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer installation-secret" {
				t.Errorf("resolve request = %s headers %v", r.Method, r.Header)
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": repositoryID, "full_name": "Acme/Renamed"})
		case "/repos/Acme/Renamed/hooks", "/repos/Acme/Renamed/hooks/8":
			hookMethods = append(hookMethods, r.Method)
			if r.Header.Get("Authorization") != "Bearer installation-secret" {
				t.Errorf("hook authorization = %q", r.Header.Get("Authorization"))
			}
			switch r.Method {
			case http.MethodGet:
				if r.URL.Query().Get("per_page") != "100" {
					t.Errorf("per_page = %q", r.URL.Query().Get("per_page"))
				}
				writeJSON(w, http.StatusOK, []map[string]any{{"id": 8, "active": true}})
				return
			case http.MethodDelete:
				w.WriteHeader(http.StatusNoContent)
				return
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body["active"] != true || !reflect.DeepEqual(body["events"], []any{"pull_request_review"}) ||
				!reflect.DeepEqual(body["config"], map[string]any{"url": "https://cb/x", "content_type": "json", "insecure_ssl": "0", "secret": "s"}) {
				t.Errorf("hook body = %+v", body)
			}
			if r.Method == http.MethodPost && body["name"] != "web" {
				t.Errorf("create name = %v", body["name"])
			}
			if _, ok := body["name"]; r.Method == http.MethodPatch && ok {
				t.Error("update unexpectedly sent hook name")
			}
			writeJSON(w, map[string]int{http.MethodPost: http.StatusCreated, http.MethodPatch: http.StatusOK}[r.Method],
				map[string]any{"id": 8, "active": body["active"], "events": body["events"], "config": body["config"]})
		case "/installation/token":
			revokes++
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
	client, err := openGitHubRepositoryHookClient(context.Background(), 77, repositoryID, "acme/original")
	if err != nil {
		t.Fatal(err)
	}
	if got := client.Repository; got.ID != repositoryID || got.FullName != "Acme/Renamed" {
		t.Errorf("repository = %+v", got)
	}
	if hooks, err := client.List(context.Background()); err != nil || len(hooks) != 1 {
		t.Fatalf("list hooks = %+v, %v", hooks, err)
	}
	if _, err := client.Create(context.Background(), desired); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Update(context.Background(), 8, desired); err != nil {
		t.Fatal(err)
	}
	if err := client.Delete(context.Background(), 8); err != nil {
		t.Fatal(err)
	}
	client.Close()
	if tokenRequests != 1 || revokes != 1 ||
		!reflect.DeepEqual(hookMethods, []string{"GET", "POST", "PATCH", "DELETE"}) {
		t.Errorf("requests: token=%d revoke=%d hooks=%v", tokenRequests, revokes, hookMethods)
	}
}

func TestGitHubHookClientErrors(t *testing.T) {
	pemBytes, _ := generateTestRSAKeyPEM(t)
	t.Setenv("GITHUB_APP_ID", "424242")
	t.Setenv("GITHUB_APP_PRIVATE_KEY", string(pemBytes))
	tests := []struct {
		name                            string
		status                          int
		kind, retryAfter                string
		mismatch, oversized, isCanceled bool
	}{
		{name: "permission denied", status: 403, kind: githubHookPermissionDenied},
		{name: "rate limited forbidden", status: 403, kind: githubHookRetryable, retryAfter: "1"},
		{name: "not found", status: 404, kind: githubHookPermanent},
		{name: "validation", status: 422, kind: githubHookPermanent},
		{name: "rate limited", status: 429, kind: githubHookRetryable},
		{name: "server failure", status: 500, kind: githubHookRetryable},
		{name: "oversized response", status: 201, kind: githubHookRetryable, oversized: true},
		{name: "identity mismatch", kind: githubHookPermanent, mismatch: true},
		{name: "context canceled", kind: githubHookRetryable, isCanceled: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			useGitHubHookServer(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/app/installations/77/access_tokens":
					writeJSON(w, http.StatusCreated, map[string]string{"token": "installation-secret"})
				case "/repos/acme/repo":
					id := int64(1234)
					if test.mismatch {
						id++
					}
					writeJSON(w, http.StatusOK, map[string]any{"id": id, "full_name": "acme/repo"})
				case "/repos/acme/repo/hooks":
					if test.oversized {
						w.WriteHeader(http.StatusCreated)
						_, _ = w.Write([]byte(strings.Repeat("x", githubAPIResponseLimit+1)))
						return
					}
					w.Header().Set("Retry-After", test.retryAfter)
					http.Error(w, "upstream-secret-marker", test.status)
				case "/installation/token":
					w.WriteHeader(http.StatusNoContent)
				}
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if test.isCanceled {
				cancel()
			}
			client, err := openGitHubRepositoryHookClient(ctx, 77, 1234, "acme/repo")
			if err == nil {
				defer client.Close()
				_, err = client.Create(ctx, githubRepositoryHook{
					Active: true, Events: []string{"pull_request_review"},
					Config: map[string]string{"url": "https://callback.example/private", "secret": "hook-secret"},
				})
			}
			var apiErr *githubHookError
			if !errors.As(err, &apiErr) || apiErr.Kind != test.kind ||
				test.isCanceled && !errors.Is(err, context.Canceled) {
				t.Fatalf("error = %#v, want kind %s", err, test.kind)
			}
			for _, secret := range []string{"callback.example", "hook-secret", "installation-secret", "upstream-secret-marker"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error leaked %q: %v", secret, err)
				}
			}
		})
	}
}
