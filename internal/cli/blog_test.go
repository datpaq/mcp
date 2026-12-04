// Copyright 2026 datpaq. Licensed under Apache-2.0. See LICENSE.

package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBlogPostsLimitOutOfRangeFailsLocally(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, limit := range []string{"0", "101"} {
		_, _, requests, err := runAPICommand(t, `{}`, "blog", "posts", "--limit", limit, "--agent")
		if err == nil || ExitCode(err) != 2 {
			t.Fatalf("--limit %s: want usage error (exit 2), got %v (exit %d)", limit, err, ExitCode(err))
		}
		if len(requests) != 0 {
			t.Fatalf("--limit %s: sent %d request(s), want none", limit, len(requests))
		}
	}
	_, _, requests, err := runAPICommand(t, `{"posts":[]}`, "blog", "posts", "--limit", "100", "--agent")
	if err != nil || len(requests) != 1 || !strings.Contains(requests[0].Path, "limit=100") {
		t.Fatalf("--limit 100: err=%v requests=%+v", err, requests)
	}
}

func TestDeclaredSpecEmitsRangeAndNotFound(t *testing.T) {
	var g APIGroup
	for _, x := range DeclaredAPIGroups() {
		if x.Name == "blog" {
			g = x
		}
	}
	out := map[string]string{}
	for _, ep := range g.Endpoints {
		var b strings.Builder
		writeSpecOperation(&b, g.Name, ep)
		out[ep.Name] = b.String()
	}
	for _, want := range []string{"minimum: 1", "maximum: 100", "minimum: 0"} {
		if !strings.Contains(out["posts"], want) {
			t.Errorf("posts spec missing %q", want)
		}
	}
	if strings.Contains(out["posts"], `"404"`) {
		t.Error("posts spec should not document 404")
	}
	if !strings.Contains(out["get"], `"404":`) {
		t.Error("get spec missing 404 response")
	}
}

func TestRenderBlogPostsTable(t *testing.T) {
	var b strings.Builder
	data := `{"posts":[{"title":"Datpaq for Power BI — Because Data Still Has to Get There and More Words","slug":"power-bi","publishedAt":"2026-11-07T10:00:00.000Z"}],"total":12,"offset":0}`
	if err := renderBlogPosts(&b, json.RawMessage(data)); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"DATE", "TITLE", "SLUG", "2026-11-07", "power-bi", "…", "Showing 1-1 of 12"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
}

func TestRenderBlogPost(t *testing.T) {
	var b strings.Builder
	data := `{"post":{"title":"Hello","slug":"hello","publishedAt":"2026-11-30T19:50:00.000Z","authorName":"Ada","categoryName":"Blog","content":"# Hi\n\nBody"}}`
	if err := renderBlogPost(&b, json.RawMessage(data)); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"Hello", "2026-11-30 · Ada · Blog", "https://datpaq.com/blog/hello", "# Hi\n\nBody"} {
		if !strings.Contains(out, want) {
			t.Errorf("post view missing %q:\n%s", want, out)
		}
	}
}

func TestBlogPostsLatestFetchesNewestBySlug(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	body := `{"posts":[{"slug":"newest-post","title":"Newest"}],"post":{"slug":"newest-post","title":"Newest","content":"text"}}`
	stdout, _, requests, err := runAPICommand(t, body, "blog", "posts", "latest", "--agent")
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	if len(requests) != 2 || requests[0].Path != "/blog/posts?limit=1" || requests[1].Path != "/blog/posts/newest-post" {
		t.Fatalf("requests = %+v", requests)
	}
	if !strings.Contains(stdout, `"content": "text"`) {
		t.Errorf("stdout missing post content:\n%s", stdout)
	}
}

func TestBlogPostsLatestNoPosts(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, _, requests, err := runAPICommand(t, `{"posts":[]}`, "blog", "posts", "latest", "--agent")
	if ExitCode(err) != 3 || len(requests) != 1 {
		t.Fatalf("want not-found exit 3 after 1 request, got err=%v exit=%d requests=%d", err, ExitCode(err), len(requests))
	}
}

func TestRenderBlogPostsOffsetPastEnd(t *testing.T) {
	var b strings.Builder
	if err := renderBlogPosts(&b, json.RawMessage(`{"posts":[],"total":17,"offset":50}`)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), "No posts at offset 50 (17 total)") {
		t.Errorf("got %q", b.String())
	}
}

func TestRenderBlogStripsControlChars(t *testing.T) {
	var b strings.Builder
	_ = renderBlogPosts(&b, json.RawMessage(`{"posts":[{"title":"Bad\tTitle\n\u001b[31mRed","slug":"s"}],"total":1}`))
	if out := b.String(); strings.Contains(out, "\x1b") || !strings.Contains(out, "Bad Title  [31mRed") {
		t.Errorf("table not sanitized: %q", out)
	}
	b.Reset()
	_ = renderBlogPost(&b, json.RawMessage(`{"post":{"title":"T","slug":"s","content":"line1\n\u001b]0;pwn\u0007line2"}}`))
	if out := b.String(); strings.Contains(out, "\x1b") || strings.Contains(out, "\a") || !strings.Contains(out, "line1\n") {
		t.Errorf("post not sanitized: %q", out)
	}
}

func TestBlogPostsLatestBadResponse(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, _, _, err := runAPICommand(t, `["not","an","object"]`, "blog", "posts", "latest", "--agent")
	if ExitCode(err) != 5 {
		t.Fatalf("want API error exit 5, got err=%v exit=%d", err, ExitCode(err))
	}
}

func TestBlogPostsLatestDryRunShowsBothRequests(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stdout, stderr, requests, err := runAPICommand(t, `{}`, "blog", "posts", "latest", "--dry-run", "--agent")
	if err != nil || len(requests) != 0 {
		t.Fatalf("dry-run: err=%v requests=%d", err, len(requests))
	}
	out := stdout + stderr
	if !strings.Contains(out, "limit=1") || !strings.Contains(out, "slug") {
		t.Errorf("dry-run should show both requests:\n%s", out)
	}
}

func TestBlogLatestListedInWhich(t *testing.T) {
	for _, e := range declaredWhichEntries() {
		if e.Command == "blog posts latest" {
			return
		}
	}
	t.Error("`blog posts latest` missing from which entries")
}

func TestBlogPostsLatestDryRunIgnoresLocalDataSource(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stdout, stderr, requests, err := runAPICommand(t, `{}`, "blog", "posts", "latest", "--dry-run", "--data-source", "local", "--agent")
	if err != nil || len(requests) != 0 || !strings.Contains(stdout+stderr, "limit=1") {
		t.Fatalf("dry-run local: err=%v requests=%d out=%s%s", err, len(requests), stdout, stderr)
	}
}

func TestCheckDeclaredRangeRejectsFractions(t *testing.T) {
	p := APIParam{Flag: "limit", Type: "int", Min: "1", Max: "100"}
	for raw, ok := range map[string]bool{"1": true, "100": true, "5.5": false, "1e+21": false, "0": false} {
		if err := CheckDeclaredRange(p, raw); (err == nil) != ok {
			t.Errorf("%s: err=%v, want ok=%v", raw, err, ok)
		}
	}
}

func TestDeclaredPathParamRejectsDotSegments(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, slug := range []string{".", ".."} {
		_, _, requests, err := runAPICommand(t, `{}`, "blog", "get", slug, "--agent")
		if ExitCode(err) != 2 || len(requests) != 0 {
			t.Fatalf("blog get %q: want usage error and no request, got err=%v exit=%d requests=%d", slug, err, ExitCode(err), len(requests))
		}
	}
}

func TestBlogPostsLatestRejectsDotSlug(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	_, _, requests, err := runAPICommand(t, `{"posts":[{"slug":".."}]}`, "blog", "posts", "latest", "--agent")
	if err == nil || len(requests) != 1 {
		t.Fatalf("want error after only the list request, got err=%v requests=%d", err, len(requests))
	}
}
