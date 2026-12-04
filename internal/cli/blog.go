// Copyright 2026 datpaq. Licensed under Apache-2.0. See LICENSE.
// Local patch: ProApi blog service.
// Skipped: the ?format=markdown / Accept: text/markdown variant of GET
// /posts/{slug}; the JSON response already carries the markdown body in
// post.content, and the client expects JSON bodies.

package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
)

const blogPostURL = "https://datpaq.com/blog/"

func init() {
	registerDeclaredAPI(APIGroup{
		Name:  "blog",
		Short: "Read the latest posts from the datpaq blog",
		Endpoints: []APIEndpoint{
			{Name: "posts", Short: "List published blog posts, newest first", Method: "GET", Path: "/blog/posts",
				Params: []APIParam{
					{Flag: "limit", Type: "int", Usage: "Posts to return (1-100, default 20)", Example: "5", Min: "1", Max: "100"},
					{Flag: "offset", Type: "int", Usage: "Posts to skip, for paging", Example: "0", Min: "0"},
				},
				Render:      renderBlogPosts,
				Subcommands: func(flags *rootFlags) []*cobra.Command { return []*cobra.Command{newBlogLatestCmd(flags)} }},
			{Name: "get", Short: "Get one published post (markdown in post.content)", Method: "GET", Path: "/blog/posts/{slug}", NotFound: true,
				Params: []APIParam{
					{Flag: "slug", In: "path", Usage: "Post slug from `datpaq blog posts`", Example: "agentic-infrastructure-where-it-stands-and-where-datpaq-fits"},
				},
				Render: renderBlogPost},
		},
	})
}

type blogPost struct {
	Title        string `json:"title"`
	Slug         string `json:"slug"`
	PublishedAt  string `json:"publishedAt"`
	AuthorName   string `json:"authorName"`
	CategoryName string `json:"categoryName"`
	Content      string `json:"content"`
}

// newBlogLatestCmd is `datpaq blog posts latest`: the newest post in full.
// It costs two requests (list with limit=1, then fetch by slug) and prints
// exactly what `datpaq blog get <slug>` would.
func newBlogLatestCmd(flags *rootFlags) *cobra.Command {
	return &cobra.Command{
		Use:         "latest",
		Short:       "Get the newest published post in full",
		Example:     "  datpaq blog posts latest\n  datpaq blog posts latest --agent",
		Args:        cobra.NoArgs,
		Annotations: map[string]string{"mcp:read-only": "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := flags.newClient()
			if err != nil {
				return err
			}
			if flags.dryRun {
				// Preview both requests (a real run always costs two) without
				// touching the local store, whatever --data-source says.
				if _, err := c.Get("/blog/posts", map[string]string{"limit": "1"}); err != nil {
					return classifyAPIError(err, flags)
				}
				data, err := c.Get("/blog/posts/{slug}", nil)
				if err != nil {
					return classifyAPIError(err, flags)
				}
				return printOutput(cmd.OutOrStdout(), data, true)
			}
			data, _, err := resolveRead(cmd.Context(), c, flags, "blog", true, "/blog/posts", map[string]string{"limit": "1"}, nil)
			if err != nil {
				return classifyAPIError(err, flags)
			}
			var list struct {
				Posts []blogPost `json:"posts"`
			}
			if err := json.Unmarshal(extractResponseData(data), &list); err != nil {
				return apiErr(fmt.Errorf("unexpected /blog/posts response: %w", err))
			}
			if len(list.Posts) == 0 || list.Posts[0].Slug == "" {
				return notFoundErr(fmt.Errorf("no published blog posts"))
			}
			if slug := list.Posts[0].Slug; slug == "." || slug == ".." {
				return apiErr(fmt.Errorf("unexpected /blog/posts response: invalid slug %q", slug))
			}
			return printReadResponseWith(cmd, flags, "blog", "/blog/posts/"+url.PathEscape(list.Posts[0].Slug), nil, renderBlogPost)
		},
	}
}

// renderBlogPosts prints `blog posts` as a table on a terminal.
func renderBlogPosts(w io.Writer, data json.RawMessage) error {
	var resp struct {
		Posts  []blogPost `json:"posts"`
		Total  int        `json:"total"`
		Offset int        `json:"offset"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return printOutput(w, data, true)
	}
	if len(resp.Posts) == 0 {
		if resp.Total > 0 {
			fmt.Fprintf(w, "No posts at offset %d (%d total).\n", resp.Offset, resp.Total)
			return nil
		}
		fmt.Fprintln(w, "No published posts.")
		return nil
	}
	tw := newTabWriter(w)
	fmt.Fprintln(tw, "DATE\tTITLE\tSLUG")
	for _, p := range resp.Posts {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", blogDate(p.PublishedAt), truncateRunes(oneLine(p.Title), 56), oneLine(p.Slug))
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(w, "\nShowing %d-%d of %d · read one: datpaq blog get <slug>\n",
		resp.Offset+1, resp.Offset+len(resp.Posts), resp.Total)
	return nil
}

// renderBlogPost prints one post (from `blog get` or `blog posts latest`).
func renderBlogPost(w io.Writer, data json.RawMessage) error {
	var resp struct {
		Post blogPost `json:"post"`
	}
	if err := json.Unmarshal(data, &resp); err != nil || resp.Post.Slug == "" {
		return printOutput(w, data, true)
	}
	p := resp.Post
	meta := []string{blogDate(p.PublishedAt)}
	for _, s := range []string{p.AuthorName, p.CategoryName} {
		if s != "" {
			meta = append(meta, oneLine(s))
		}
	}
	fmt.Fprintf(w, "%s\n%s\n%s\n\n%s\n", bold(oneLine(p.Title)), strings.Join(meta, " · "),
		blogPostURL+oneLine(p.Slug), stripControl(strings.TrimSpace(p.Content)))
	return nil
}

func blogDate(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

// oneLine replaces control characters (tabs, newlines, ESC) with spaces so a
// field can't break table columns or inject terminal escape sequences.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

// stripControl drops control characters except newlines and tabs, keeping
// markdown layout while blocking terminal escape sequences.
func stripControl(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
}
