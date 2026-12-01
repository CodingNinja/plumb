package mcp

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// MCP roots (APP_DESIGN 12.2, repo resolution step 2): a client that announces its workspace folders lets a
// user-scope server, started in the wrong folder, still find the right repository. The list is asked for on the
// first call that needs it and again after the client says it changed (notifications/roots/list_changed).

// rootsWait bounds the roots/list request: a client that never answers must not hold up a tool call.
const rootsWait = 3 * time.Second

// rootsCache is the client's folders, remembered until it says they changed.
type rootsCache struct {
	mu    sync.Mutex
	known bool
	dirs  []string
}

func (c *rootsCache) invalidate() {
	c.mu.Lock()
	c.known, c.dirs = false, nil
	c.mu.Unlock()
}

// sessionKey carries the client's session to code that asks it for roots.
type sessionKey struct{}

// rootDirs returns the folders the client announced (absolute paths of its file:// roots), or none when it has no
// roots, refuses the request or does not answer in time.
func (b *Bridge) rootDirs(ctx context.Context) []string {
	b.roots.mu.Lock()
	defer b.roots.mu.Unlock()
	if b.roots.known {
		return b.roots.dirs
	}
	ss, _ := ctx.Value(sessionKey{}).(*sdk.ServerSession)
	if ss == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, rootsWait)
	defer cancel()
	res, err := ss.ListRoots(ctx, nil)
	if err != nil || res == nil {
		if ctx.Err() == nil { // an honest "no roots": remember it; a timeout is tried again next call
			b.roots.known = true
		}
		return nil
	}
	var dirs []string
	for _, r := range res.Roots {
		if d := rootPath(r.URI); d != "" {
			dirs = append(dirs, d)
		}
	}
	b.roots.known, b.roots.dirs = true, dirs
	return dirs
}

// rootPath turns a file:// root into an absolute path; anything else is "".
func rootPath(uri string) string {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" || (u.Host != "" && u.Host != "localhost") {
		return ""
	}
	if p := filepath.Clean(u.Path); filepath.IsAbs(p) {
		return p
	}
	return ""
}

// rootRepo picks the repository folder from the client's roots: the only root; or, of several, the one the working
// directory is inside. Several roots with no way to choose is an error that lists them and asks for repo_path.
// ok is false when the client announced no usable roots.
func (b *Bridge) rootRepo(ctx context.Context) (path string, ok bool, err error) {
	dirs := b.rootDirs(ctx)
	switch len(dirs) {
	case 0:
		return "", false, nil
	case 1:
		return dirs[0], true, nil
	}
	if wd, werr := b.cfg.Getwd(); werr == nil {
		for _, d := range dirs {
			if wd == d || strings.HasPrefix(wd, d+string(filepath.Separator)) {
				return d, true, nil
			}
		}
	}
	return "", false, fmt.Errorf("your editor has several folders open (%s) and Plumb can't tell which one you mean: pass repo_path with the folder to use", strings.Join(dirs, ", "))
}
