package kettei

import (
	"context"
	"errors"
	"testing"
)

type voterResponse struct {
	granted bool
	reason  string
	err     error
}

// stubVoter is a configurable Voter used across the test suite.
//
// attrs controls which attributes the voter supports. responses allows a
// different outcome per attribute; any attribute not present in responses
// falls back to defaultResp.
type stubVoter struct {
	attrs       map[string]bool
	responses   map[string]voterResponse
	defaultResp voterResponse
}

func (v *stubVoter) Support(attribute string, _ any) bool {
	return v.attrs[attribute]
}

func (v *stubVoter) VoteOnAttribute(_ context.Context, attribute string, _ any) (bool, string, error) {
	if resp, ok := v.responses[attribute]; ok {
		return resp.granted, resp.reason, resp.err
	}

	return v.defaultResp.granted, v.defaultResp.reason, v.defaultResp.err
}

func grantingVoter(attrs ...string) *stubVoter {
	return &stubVoter{attrs: attrSet(attrs), defaultResp: voterResponse{granted: true}}
}

func denyingVoter(attrs ...string) *stubVoter {
	return &stubVoter{attrs: attrSet(attrs), defaultResp: voterResponse{granted: false}}
}

func abstainingVoter() *stubVoter {
	return &stubVoter{attrs: map[string]bool{}}
}

func erroringVoter(err error, attrs ...string) *stubVoter {
	return &stubVoter{attrs: attrSet(attrs), defaultResp: voterResponse{err: err}}
}

func attrSet(attrs []string) map[string]bool {
	set := make(map[string]bool, len(attrs))
	for _, attr := range attrs {
		set[attr] = true
	}

	return set
}

func TestNewDecisionMaker(t *testing.T) {
	t.Parallel()

	voters := []Voter{grantingVoter("eat")}

	maker := NewDecisionMaker(DecisionMakerConfig{
		Voters:                             voters,
		Strategy:                           StrategyConsensus,
		AllowIfAllAbstainDecisions:         true,
		AllowIfEqualGrantedDeniedDecisions: true,
	})

	if maker.strategy != StrategyConsensus {
		t.Errorf("strategy = %d, want %d", maker.strategy, StrategyConsensus)
	}

	if len(maker.voters) != 1 {
		t.Errorf("len(voters) = %d, want 1", len(maker.voters))
	}

	if !maker.allowIfAllAbstainDecisions {
		t.Error("allowIfAllAbstainDecisions = false, want true")
	}

	if !maker.allowIfEqualGrantedDeniedDecisions {
		t.Error("allowIfEqualGrantedDeniedDecisions = false, want true")
	}
}

func TestNewDefaultDecisionMaker(t *testing.T) {
	t.Parallel()

	voter := grantingVoter("eat")

	maker := NewDefaultDecisionMaker(voter)

	if maker.strategy != StrategyUnanimous {
		t.Errorf("strategy = %d, want StrategyUnanimous", maker.strategy)
	}

	if !maker.allowIfAllAbstainDecisions {
		t.Error("allowIfAllAbstainDecisions = false, want true")
	}

	if len(maker.voters) != 1 || maker.voters[0] != voter {
		t.Error("voters were not forwarded as configured")
	}
}

func TestDecide_InvalidStrategy(t *testing.T) {
	t.Parallel()

	maker := NewDecisionMaker(DecisionMakerConfig{Strategy: Strategy(99)})

	ok, reasons, err := maker.Decide(context.Background(), []string{"eat"}, nil)
	if !errors.Is(err, ErrInvalidStrategy) {
		t.Fatalf("err = %v, want ErrInvalidStrategy", err)
	}

	if ok {
		t.Error("ok = true, want false")
	}

	if reasons != nil {
		t.Errorf("reasons = %v, want nil", reasons)
	}
}

func TestDecideAffirmative(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		voters                     []Voter
		allowIfAllAbstainDecisions bool
		wantOK                     bool
		wantErr                    error
	}{
		"grants when any voter grants": {
			voters: []Voter{denyingVoter("eat"), grantingVoter("eat")},
			wantOK: true,
		},
		"denies when every supporting voter denies": {
			voters: []Voter{denyingVoter("eat"), denyingVoter("eat")},
			wantOK: false,
		},
		"falls back to allowIfAllAbstainDecisions=false when every voter abstains": {
			voters:                     []Voter{abstainingVoter()},
			allowIfAllAbstainDecisions: false,
			wantOK:                     false,
		},
		"falls back to allowIfAllAbstainDecisions=true when every voter abstains": {
			voters:                     []Voter{abstainingVoter()},
			allowIfAllAbstainDecisions: true,
			wantOK:                     true,
		},
		"propagates voter errors": {
			voters:  []Voter{erroringVoter(errBoom, "eat")},
			wantErr: errBoom,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			maker := NewDecisionMaker(DecisionMakerConfig{
				Voters:                     tt.voters,
				Strategy:                   StrategyAffirmative,
				AllowIfAllAbstainDecisions: tt.allowIfAllAbstainDecisions,
			})

			ok, _, err := maker.Decide(context.Background(), []string{"eat"}, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
		})
	}
}

func TestDecideAffirmative_StopsOnFirstGrant(t *testing.T) {
	t.Parallel()

	calledSecondVoter := false

	secondVoter := denyingVoter("eat")
	firstVoter := grantingVoter("eat")

	maker := NewDecisionMaker(DecisionMakerConfig{
		Voters:   []Voter{firstVoter, countingVoter(&calledSecondVoter, secondVoter)},
		Strategy: StrategyAffirmative,
	})

	ok, _, err := maker.Decide(context.Background(), []string{"eat"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if !ok {
		t.Error("ok = false, want true")
	}

	if calledSecondVoter {
		t.Error("second voter was consulted even though the first voter already granted access")
	}
}

// countingVoter wraps a Voter and flips *called to true whenever VoteOnAttribute runs.
type trackingVoter struct {
	Voter

	called *bool
}

func (v *trackingVoter) Support(attribute string, subject any) bool {
	return v.Voter.Support(attribute, subject)
}

func (v *trackingVoter) VoteOnAttribute(
	ctx context.Context,
	attribute string,
	subject any,
) (bool, string, error) {
	*v.called = true

	//nolint:wrapcheck // test helper forwards the wrapped voter's error verbatim for call-tracking purposes
	return v.Voter.VoteOnAttribute(ctx, attribute, subject)
}

func countingVoter(called *bool, voter Voter) Voter {
	return &trackingVoter{Voter: voter, called: called}
}

func TestDecideConsensus(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		voters                             []Voter
		allowIfAllAbstainDecisions         bool
		allowIfEqualGrantedDeniedDecisions bool
		wantOK                             bool
		wantErr                            error
	}{
		"grants when granted votes outnumber denied": {
			voters: []Voter{grantingVoter("eat"), grantingVoter("eat"), denyingVoter("eat")},
			wantOK: true,
		},
		"denies when denied votes outnumber granted": {
			voters: []Voter{denyingVoter("eat"), denyingVoter("eat"), grantingVoter("eat")},
			wantOK: false,
		},
		"equal non-zero votes fall back to allowIfEqualGrantedDeniedDecisions=true": {
			voters:                             []Voter{grantingVoter("eat"), denyingVoter("eat")},
			allowIfEqualGrantedDeniedDecisions: true,
			wantOK:                             true,
		},
		"equal non-zero votes fall back to allowIfEqualGrantedDeniedDecisions=false": {
			voters:                             []Voter{grantingVoter("eat"), denyingVoter("eat")},
			allowIfEqualGrantedDeniedDecisions: false,
			wantOK:                             false,
		},
		"falls back to allowIfAllAbstainDecisions when every voter abstains": {
			voters:                     []Voter{abstainingVoter(), abstainingVoter()},
			allowIfAllAbstainDecisions: true,
			wantOK:                     true,
		},
		"propagates voter errors": {
			voters:  []Voter{erroringVoter(errBoom, "eat")},
			wantErr: errBoom,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			maker := NewDecisionMaker(DecisionMakerConfig{
				Voters:                             tt.voters,
				Strategy:                           StrategyConsensus,
				AllowIfAllAbstainDecisions:         tt.allowIfAllAbstainDecisions,
				AllowIfEqualGrantedDeniedDecisions: tt.allowIfEqualGrantedDeniedDecisions,
			})

			ok, _, err := maker.Decide(context.Background(), []string{"eat"}, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
		})
	}
}

func TestDecideUnanimous(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		voters                     []Voter
		attributes                 []string
		allowIfAllAbstainDecisions bool
		wantOK                     bool
		wantErr                    error
	}{
		"grants when every supporting voter grants": {
			voters:     []Voter{grantingVoter("eat"), grantingVoter("eat")},
			attributes: []string{"eat"},
			wantOK:     true,
		},
		"denies as soon as a single voter denies any attribute": {
			voters:     []Voter{grantingVoter("eat"), denyingVoter("eat")},
			attributes: []string{"eat"},
			wantOK:     false,
		},
		"denies if any requested attribute is denied, even after others were granted": {
			voters:     []Voter{grantingVoter("eat", "sleep"), denyingVoter("eat", "sleep")},
			attributes: []string{"sleep", "eat"},
			wantOK:     false,
		},
		"falls back to allowIfAllAbstainDecisions when every voter abstains": {
			voters:                     []Voter{abstainingVoter()},
			attributes:                 []string{"eat"},
			allowIfAllAbstainDecisions: true,
			wantOK:                     true,
		},
		"propagates voter errors": {
			voters:     []Voter{erroringVoter(errBoom, "eat")},
			attributes: []string{"eat"},
			wantErr:    errBoom,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			maker := NewDecisionMaker(DecisionMakerConfig{
				Voters:                     tt.voters,
				Strategy:                   StrategyUnanimous,
				AllowIfAllAbstainDecisions: tt.allowIfAllAbstainDecisions,
			})

			ok, _, err := maker.Decide(context.Background(), tt.attributes, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if ok != tt.wantOK {
				t.Errorf("ok = %v, want %v", ok, tt.wantOK)
			}
		})
	}
}

func TestDecide_CollectsReasons(t *testing.T) {
	t.Parallel()

	voter := &stubVoter{
		attrs:       attrSet([]string{"eat"}),
		defaultResp: voterResponse{granted: false, reason: "not hungry"},
	}

	maker := NewDecisionMaker(DecisionMakerConfig{
		Voters:   []Voter{voter},
		Strategy: StrategyAffirmative,
	})

	_, reasons, err := maker.Decide(context.Background(), []string{"eat"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}

	if len(reasons) != 1 {
		t.Fatalf("len(reasons) = %d, want 1", len(reasons))
	}

	if reasons[0].Reason != "not hungry" || reasons[0].Attribute != "eat" || reasons[0].Voter != voter {
		t.Errorf("reasons[0] = %+v, unexpected content", reasons[0])
	}
}

var errBoom = errors.New("boom")
