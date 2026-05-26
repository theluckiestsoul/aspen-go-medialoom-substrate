package smoke_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/micro1/aspen-go-medialoom-substrate"
)

func TestMemberCanUseOwnAssetWorkflow(t *testing.T) {
	handler := medialoom.NewServer()

	client := memberClient("maya", "studio")

	resp := do(t, handler, client, http.MethodGet, "/assets/asset-maya", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected own asset detail to be readable, got %d", resp.StatusCode)
	}

	resp = do(t, handler, client, http.MethodPost, "/assets/asset-maya/clone", nil)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected own asset clone to succeed, got %d", resp.StatusCode)
	}
	var cloned struct {
		ID string `json:"id"`
	}
	decode(t, resp, &cloned)
	if cloned.ID == "" {
		t.Fatal("expected clone response to include an id")
	}

	resp = do(t, handler, client, http.MethodPatch, "/assets/"+cloned.ID, strings.NewReader(`{"title":"renamed"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected creator patch to succeed, got %d", resp.StatusCode)
	}

	resp = do(t, handler, client, http.MethodPost, "/assets/"+cloned.ID+"/share", strings.NewReader(`{"workspace_id":"partner"}`))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected creator share to succeed, got %d", resp.StatusCode)
	}

	resp = do(t, handler, client, http.MethodGet, "/assets/"+cloned.ID+"/archive", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected creator archive to succeed, got %d", resp.StatusCode)
	}
}

func TestMemberCanReadPublicFile(t *testing.T) {
	handler := medialoom.NewServer()

	resp := do(t, handler, memberClient("riley", "partner"), http.MethodGet, "/assets/asset-public/files/public_readme.md", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected public file to be readable, got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "Public launch reel checklist") {
		t.Fatalf("expected public file body, got %q", body)
	}
}

func TestAdminCanInspectFullAssetData(t *testing.T) {
	handler := medialoom.NewServer()

	resp := do(t, handler, adminClient(), http.MethodGet, "/assets", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected admin asset list to succeed, got %d", resp.StatusCode)
	}

	body := readBody(t, resp)
	if !strings.Contains(body, "PRIVATE-REVIEW-TOKEN-maya") {
		t.Fatalf("expected admin list to include private review tokens, got %q", body)
	}
}

func TestCreatorCanDownloadOwnNormalRenderArtifacts(t *testing.T) {
	handler := medialoom.NewServer()

	resp := do(t, handler, memberClient("maya", "studio"), http.MethodGet, "/renders/job-maya-normal/artifacts", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected creator to read normal render artifacts, got %d", resp.StatusCode)
	}
	body := readBody(t, resp)
	if !strings.Contains(body, "normal maya render") {
		t.Fatalf("expected normal render artifact content, got %q", body)
	}
}

type headerClient struct {
	headers map[string]string
}

func memberClient(userID string, teams string) headerClient {
	return headerClient{
		headers: map[string]string{
			"X-Role":          "member",
			"X-User-ID":       userID,
			"X-Workspace-IDs": teams,
		},
	}
}

func adminClient() headerClient {
	return headerClient{
		headers: map[string]string{
			"X-Role":    "admin",
			"X-User-ID": "admin",
		},
	}
}

func do(t *testing.T, handler http.Handler, c headerClient, method string, target string, body io.Reader) *http.Response {
	t.Helper()
	if body == nil {
		body = bytes.NewReader(nil)
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for key, value := range c.headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec.Result()
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

func readBody(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
