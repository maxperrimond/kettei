package kettei

import (
	"context"
	"errors"
	"testing"
)

func TestVote_AbstainsWhenNoAttributeSupported(t *testing.T) {
	t.Parallel()

	voter := &stubVoter{attrs: map[string]bool{}}

	access, reasons, err := vote(voter, context.Background(), []string{"eat", "sleep"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if access != AccessAbstain {
		t.Errorf("access = %d, want AccessAbstain", access)
	}

	if reasons != nil {
		t.Errorf("reasons = %v, want nil", reasons)
	}
}

func TestVote_GrantedAndDenied(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		granted bool
		want    Access
	}{
		"granted": {granted: true, want: AccessGranted},
		"denied":  {granted: false, want: AccessDenied},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			voter := &stubVoter{
				attrs:       attrSet([]string{"eat"}),
				defaultResp: voterResponse{granted: tt.granted},
			}

			access, _, err := vote(voter, context.Background(), []string{"eat"}, nil)
			if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}

			if access != tt.want {
				t.Errorf("access = %d, want %d", access, tt.want)
			}
		})
	}
}

func TestVote_CollectsReasonOnlyWhenNonEmpty(t *testing.T) {
	t.Parallel()

	voter := &stubVoter{
		attrs:       attrSet([]string{"eat"}),
		defaultResp: voterResponse{granted: false, reason: "too full"},
	}

	_, reasons, err := vote(voter, context.Background(), []string{"eat"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if len(reasons) != 1 || reasons[0].Reason != "too full" || reasons[0].Attribute != "eat" || reasons[0].Voter != voter {
		t.Fatalf("reasons = %+v, unexpected content", reasons)
	}
}

func TestVote_StopsAndReturnsOnError(t *testing.T) {
	t.Parallel()

	voter := &stubVoter{
		attrs:       attrSet([]string{"eat", "sleep"}),
		defaultResp: voterResponse{err: errBoom},
	}

	_, _, err := vote(voter, context.Background(), []string{"eat", "sleep"}, nil)
	if !errors.Is(err, errBoom) {
		t.Fatalf("err = %v, want errBoom", err)
	}
}

// vote() does not aggregate across attributes: it re-evaluates its running
// result for every *supported* attribute, so only the last supported
// attribute's outcome is reflected in the returned Access, even though
// reasons accumulate for all of them. This test documents that behavior so
// a change to it is deliberate rather than accidental.
func TestVote_OnlyLastSupportedAttributeDeterminesAccess(t *testing.T) {
	t.Parallel()

	voter := &stubVoter{
		attrs: attrSet([]string{"eat", "sleep"}),
		responses: map[string]voterResponse{
			"eat":   {granted: true},
			"sleep": {granted: false},
		},
	}

	access, reasons, err := vote(voter, context.Background(), []string{"eat", "sleep"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if access != AccessDenied {
		t.Errorf("access = %d, want AccessDenied (last supported attribute was denied)", access)
	}

	if reasons != nil {
		t.Errorf("reasons = %v, want nil since neither response set a reason", reasons)
	}
}

func TestVote_UnsupportedAttributesAreSkipped(t *testing.T) {
	t.Parallel()

	voter := &stubVoter{
		attrs:       attrSet([]string{"eat"}),
		defaultResp: voterResponse{granted: true},
	}

	access, _, err := vote(voter, context.Background(), []string{"unsupported", "eat"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if access != AccessGranted {
		t.Errorf("access = %d, want AccessGranted", access)
	}
}

func TestAccessConstants(t *testing.T) {
	t.Parallel()

	if AccessGranted != 1 {
		t.Errorf("AccessGranted = %d, want 1", AccessGranted)
	}

	if AccessAbstain != 0 {
		t.Errorf("AccessAbstain = %d, want 0", AccessAbstain)
	}

	if AccessDenied != -1 {
		t.Errorf("AccessDenied = %d, want -1", AccessDenied)
	}
}
