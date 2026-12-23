// hugo5379 reproduces a deadlock that was fixed in Hugo.
//
// Upstream: https://github.com/gohugoio/hugo/pull/5379
//
// A page's content is built once, in a helper goroutine, with a timeout so
// that a shortcode which loops back to the page cannot hang the build. The
// helper locked contentInitMu and rendered the shortcodes. A shortcode asking
// for .WordCount of the same page waited for the content initialisation that
// was already in progress. When the timeout ended that wait, both the helper
// and the renderer went on to the plain-text initialisation, which locks
// contentInitMu while the helper still holds it. The fix takes the mutex in
// the goroutine that waits for the timeout, so it is released when the
// timeout fires, and makes the helper stop once the context is done.
//
// want: ok
package main

import (
	"context"
	"sync"
	"time"
)

type Page struct {
	contentInit   sync.Once
	plainInit     sync.Once
	contentInitMu sync.Mutex
	content       string
	plain         string
}

// renderShortcodes executes the page's shortcode: {{ .Page.WordCount }}.
func (p *Page) renderShortcodes() {
	p.WordCount()
}

func (p *Page) initContent() {
	p.contentInit.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		c := make(chan error, 1)

		p.contentInitMu.Lock()
		defer p.contentInitMu.Unlock()

		go func() {
			p.renderShortcodes()
			select {
			case <-ctx.Done():
				return
			default:
			}
			p.content = "content"
			c <- nil
		}()

		select {
		case <-ctx.Done():
			// Timed out: most likely a shortcode that loops.
		case <-c:
		}
	})
}

func (p *Page) initPlain() {
	p.plainInit.Do(func() {
		p.contentInitMu.Lock()
		p.plain = "plain"
		p.contentInitMu.Unlock()
	})
}

func (p *Page) WordCount() {
	p.initContent()
	p.initPlain()
}

func main() {
	p := &Page{}
	// The page template uses {{ .WordCount }}.
	p.WordCount()
}
