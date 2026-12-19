// Package hugo5379 models a deadlock in Hugo's page content initialisation.
//
//	Upstream: https://github.com/gohugoio/hugo/pull/5379
//	Kind:     deadlock (a mutex still held when it is needed again)
//
// A page's content is built once, in a helper goroutine, with a timeout so
// that a shortcode which loops back to the page cannot hang the build. The
// helper locked contentInitMu and rendered the shortcodes. A shortcode asking
// for .WordCount of the same page waited for the content initialisation that
// was already in progress. When the timeout ended that wait, both the helper
// and the renderer carried on into the plain-text initialisation, which locks
// contentInitMu while the helper still holds it. The fix takes the mutex in
// the goroutine that waits for the timeout, so it is released when the
// timeout fires, and makes the helper stop once the context is done.
package hugo5379

import "github.com/cB-Sigma/gotlaplus/tla"

// Model renders one page whose shortcode calls .WordCount on that same page.
// With fixed true the mutex is held by the waiting goroutine instead of the
// helper.
func Model(fixed bool) func() {
	return func() {
		contentInit := tla.NewOnce("contentInit")
		plainInit := tla.NewOnce("plainInit")
		contentInitMu := tla.NewMutex("contentInitMu")

		var wordCount func()

		// The shortcode template: {{ .Page.WordCount }}.
		renderShortcodes := func() { wordCount() }

		initContent := func() {
			contentInit.Do(func() {
				timeout := tla.NewChan[struct{}]("ctx.Done", 0)
				tla.GoNamed("timer", timeout.Close)
				built := tla.NewChan[struct{}]("built", 1)

				if fixed {
					contentInitMu.Lock()
					defer contentInitMu.Unlock()
				}

				tla.GoNamed("contentBuilder", func() {
					if !fixed {
						contentInitMu.Lock()
						defer contentInitMu.Unlock()
					}
					renderShortcodes()
					if fixed {
						timedOut := tla.Select(
							timeout.OnRecv(func(struct{}, bool) {}),
							tla.Default(func() {}),
						) == 0
						if timedOut {
							return
						}
					}
					built.Send(struct{}{})
				})

				tla.Select(
					timeout.OnRecv(func(struct{}, bool) {}),
					built.OnRecv(func(struct{}, bool) {}),
				)
			})
		}

		initPlain := func() {
			plainInit.Do(func() {
				contentInitMu.Lock()
				contentInitMu.Unlock()
			})
		}

		wordCount = func() {
			initContent()
			initPlain()
		}

		// The page renderer executes the page template, which uses
		// {{ .WordCount }}.
		wordCount()
	}
}
