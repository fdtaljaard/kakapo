package service

import (
	"context"
	"testing"

	"sqlmonitor/internal/domain"
)

// Record a decision answers with the record and with what the row's Copy adds under the block it was
// given when the page was read (domain.RecordHandover): the page joins the two and words nothing. The
// stored record keeps no such text.
func TestRecordDecisionCarriesItsCopyText(t *testing.T) {
	ctx := context.Background()
	svc, st, _, _, _ := newAIService(t)
	srv, err := st.InsertServer(ctx, domain.ServerInput{Name: "A", Host: "a.invalid", Auth: domain.AuthWindows}, domain.ConnectionInfo{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := svc.RecordDecision(ctx, srv.ID, "Sales", domain.DecisionInput{Choice: domain.ChoiceKeep, Verdict: domain.DecisionVerdicts[0], Reason: "the vendor's call"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Line == "" || r.Handover != "Decided since\n"+r.Line {
		t.Errorf("the answer carries the line %q and the text %q", r.Line, r.Handover)
	}
	stored, err := svc.Decisions(ctx, srv.ID, "Sales")
	if err != nil || len(stored) != 1 || stored[0].ID != r.ID || stored[0].Handover != "" {
		t.Errorf("the stored records: %+v, %v", stored, err)
	}
}
