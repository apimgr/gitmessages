package web

import (
	"testing"

	"github.com/apimgr/gitmessages/src/config"
)

func TestServerPageRegistryDefinesEnabledPredicates(t *testing.T) {
	for _, hub := range []string{"/server/preferences", "/server/help"} {
		registry := serverPageRegistry(hub)
		pages := registeredServerPages(hub)
		if len(registry) == 0 {
			t.Fatalf("hub %s has no registered pages", hub)
		}
		for _, page := range registry {
			if page.Enabled == nil {
				t.Errorf("page %s has no configuration predicate", page.Path)
			}
		}
		for _, page := range pages {
			if page.Enabled == nil || !page.Enabled(config.Get()) {
				t.Errorf("registered page %s is not enabled for the current project configuration", page.Path)
			}
		}
		if len(pages) != len(registry) {
			t.Errorf("hub %s registered %d enabled pages, want %d", hub, len(pages), len(registry))
		}
	}
}
