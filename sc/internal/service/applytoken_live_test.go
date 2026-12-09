package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"sqlmonitor/internal/domain"
)

// TestPreviewTokenLive checks the preview token against a real server
// (docs/architecture-review-2026-12-09.md, 5.2) when SQLMONITOR_TEST_HOST names a server,
// SQLMONITOR_TEST_DB a database on it and SQLMONITOR_TEST_TOKEN is 1. It writes nothing to the server.
//
// What it proves: a preview built twice from an unchanged server has the same token, for every fix
// that can be previewed on that database now (each fix on its own, and every fix a card offers, with
// the options the card gives it), also when the second preview is built from the options the first
// one echoed, which is what Apply sends. A token that differed here would refuse every Apply of
// that fix. And an apply that names another preview is refused with nothing run and nothing logged.
func TestPreviewTokenLive(t *testing.T) {
	host, dbName := os.Getenv("SQLMONITOR_TEST_HOST"), os.Getenv("SQLMONITOR_TEST_DB")
	if host == "" || dbName == "" || os.Getenv("SQLMONITOR_TEST_TOKEN") != "1" {
		t.Skip("set SQLMONITOR_TEST_HOST, SQLMONITOR_TEST_DB and SQLMONITOR_TEST_TOKEN=1 to check the preview token on a real server")
	}
	ctx := context.Background()
	s, serverID, _ := liveService(t, host)

	// Every fix on its own, and every fix a card offers now with its options.
	type ask struct {
		fixID   string
		options map[string]string
	}
	asks, seen := []ask{}, map[string]bool{}
	add := func(fixID string, options map[string]string) {
		keys := make([]string, 0, len(options))
		for k := range options {
			keys = append(keys, k+"="+options[k])
		}
		sort.Strings(keys)
		key := fixID + "|" + strings.Join(keys, "|")
		if !seen[key] {
			seen[key] = true
			asks = append(asks, ask{fixID, options})
		}
	}
	for _, def := range domain.FixDefs {
		add(def.ID, nil)
	}
	for _, card := range domain.CardDefs {
		detail, err := s.CardDetail(ctx, serverID, dbName, string(card.ID))
		if err != nil {
			t.Fatalf("card %s: %v", card.ID, err)
		}
		for _, f := range detail.Fixes {
			add(f.ID, f.Options)
		}
	}

	type shown struct {
		ask
		preview domain.FixPreview
	}
	stable, skipped := []shown{}, []string{}
	for _, a := range asks {
		first, err := s.PreviewFixWithOptions(ctx, serverID, dbName, a.fixID, a.options)
		if err != nil {
			// Its finding did not fire here, or it needs options no card gave: nothing to compare.
			// Named in the log, so what this run did not prove is on record.
			skipped = append(skipped, fmt.Sprintf("%s (%v)", a.fixID, err))
			continue
		}
		if first.Token == "" || first.Token != domain.PreviewToken(a.fixID, first) {
			t.Errorf("%s: token %q is not the token of its own preview", a.fixID, first.Token)
			continue
		}
		again, err := s.PreviewFixWithOptions(ctx, serverID, dbName, a.fixID, a.options)
		if err != nil {
			t.Errorf("%s: the second preview failed: %v", a.fixID, err)
			continue
		}
		if again.Token != first.Token {
			t.Errorf("%s %v: two previews of an unchanged server differ:\n--- first\n%s\n--- second\n%s", a.fixID, a.options, first.Statement, again.Statement)
			continue
		}
		// Apply sends the options the preview echoed, not the ones it was asked with.
		echoed, err := s.PreviewFixWithOptions(ctx, serverID, dbName, a.fixID, first.Options)
		if err != nil {
			t.Errorf("%s: the preview from its echoed options failed: %v", a.fixID, err)
			continue
		}
		if echoed.Token != first.Token {
			t.Errorf("%s: the preview from its echoed options %v differs from the one asked with %v:\n--- asked\n%s\n--- echoed\n%s",
				a.fixID, first.Options, a.options, first.Statement, echoed.Statement)
			continue
		}
		if first.Statement != "" {
			stable = append(stable, shown{a, first})
		}
	}
	names := []string{}
	for _, p := range stable {
		names = append(names, p.fixID)
	}
	t.Logf("%d of %d previews could be built and have a statement; all stable: %s", len(stable), len(asks), strings.Join(names, ", "))
	t.Logf("%d previews could not be built here, so their tokens are not proven by this run:\n  %s", len(skipped), strings.Join(skipped, "\n  "))
	if len(stable) == 0 {
		t.Fatal("no fix could be previewed on this database: nothing was checked")
	}

	// An apply that names another preview: refused, nothing run, nothing logged.
	changesBefore, err := s.ListChanges(ctx, serverID, dbName, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range stable {
		_, err := s.ApplyPreviewedFix(ctx, serverID, dbName, p.fixID, p.preview.Options, "the-token-of-another-preview")
		var se *Error
		if !errors.As(err, &se) || se.Kind != KindConflict || !strings.Contains(se.Msg, "look at the preview again") {
			t.Errorf("%s with another preview's token: %v, want the KindConflict that names the preview", p.fixID, err)
		}
	}
	changesAfter, err := s.ListChanges(ctx, serverID, dbName, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(changesAfter) != len(changesBefore) {
		t.Errorf("refused applies logged changes: %d before, %d after", len(changesBefore), len(changesAfter))
	}
	if has, err := s.store.HasActions(ctx, serverID); err != nil || has {
		t.Errorf("refused applies wrote to kakapo's own log: %v %v", has, err)
	}
	fmt.Fprintln(os.Stderr, "preview token: refused", len(stable), "applies that named another preview; nothing was run")
}
