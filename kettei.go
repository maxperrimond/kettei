// Package kettei implements Symfony-style voters and decision makers for
// building attribute-based access control decisions in Go.
package kettei

import (
	"context"
	"errors"
)

type (
	// Strategy identifies how a DecisionMaker aggregates its voters' votes into a final access decision.
	Strategy int

	// DecisionMakerConfig configures a DecisionMaker built with NewDecisionMaker.
	DecisionMakerConfig struct {
		Voters                             []Voter
		Strategy                           Strategy
		AllowIfAllAbstainDecisions         bool
		AllowIfEqualGrantedDeniedDecisions bool
	}

	// DecisionMaker decides whether access is granted for a set of attributes and a subject, based on its voters.
	DecisionMaker struct {
		voters                             []Voter
		strategy                           Strategy
		allowIfAllAbstainDecisions         bool
		allowIfEqualGrantedDeniedDecisions bool
	}

	// Reason explains why a particular Voter voted the way it did for a given attribute.
	Reason struct {
		Voter     Voter
		Attribute string
		Reason    string
	}
)

// Voting strategies supported by DecisionMaker.
const (
	StrategyAffirmative = iota
	StrategyConsensus
	StrategyUnanimous
)

// ErrInvalidStrategy is returned by DecisionMaker.Decide when it was built with an unknown Strategy.
var ErrInvalidStrategy = errors.New("invalid strategy")

// NewDecisionMaker builds a DecisionMaker from the given config.
func NewDecisionMaker(config DecisionMakerConfig) *DecisionMaker {
	return &DecisionMaker{
		voters:                             config.Voters,
		strategy:                           config.Strategy,
		allowIfAllAbstainDecisions:         config.AllowIfAllAbstainDecisions,
		allowIfEqualGrantedDeniedDecisions: config.AllowIfEqualGrantedDeniedDecisions,
	}
}

// NewDefaultDecisionMaker builds a DecisionMaker using the StrategyUnanimous strategy, allowing access when every
// voter abstains. This covers the most common use case.
func NewDefaultDecisionMaker(voters ...Voter) *DecisionMaker {
	return NewDecisionMaker(DecisionMakerConfig{
		Voters:                     voters,
		Strategy:                   StrategyUnanimous,
		AllowIfAllAbstainDecisions: true,
	})
}

// Decide decides whether the access is possible or not.
func (maker *DecisionMaker) Decide(
	ctx context.Context,
	attributes []string,
	subject any,
) (bool, []*Reason, error) {
	switch maker.strategy {
	case StrategyAffirmative:
		return maker.decideAffirmative(ctx, attributes, subject)
	case StrategyConsensus:
		return maker.decideConsensus(ctx, attributes, subject)
	case StrategyUnanimous:
		return maker.decideUnanimous(ctx, attributes, subject)
	default:
		return false, nil, ErrInvalidStrategy
	}
}

// Grants access if any voter returns an affirmative response.
//
// If all voters abstained from voting, the decision will be based on the allowIfAllAbstainDecisions property value
// (defaults to false).
func (maker *DecisionMaker) decideAffirmative(
	ctx context.Context,
	attributes []string,
	subject any,
) (bool, []*Reason, error) {
	var deny int

	var reasons []*Reason
	for _, voter := range maker.voters {
		result, voterReasons, err := vote(voter, ctx, attributes, subject)
		if len(voterReasons) > 0 {
			reasons = append(reasons, voterReasons...)
		}

		if err != nil {
			return false, reasons, err
		}

		switch result {
		case AccessGranted:
			return true, reasons, nil
		case AccessDenied:
			deny++
		case AccessAbstain:
		}
	}

	if deny > 0 {
		return false, reasons, nil
	}

	return maker.allowIfAllAbstainDecisions, reasons, nil
}

// Grants access if there is consensus of granted against denied responses.
//
// Consensus means majority-rule (ignoring abstains) rather than unanimous agreement (ignoring abstains).
// If you require unanimity, see UnanimousBased.
//
// If there were an equal number of grant and deny votes, the decision will be based on the
// allowIfEqualGrantedDeniedDecisions property value (defaults to true).
//
// If all voters abstained from voting, the decision will be based on the allowIfAllAbstainDecisions property value
// (defaults to false).
func (maker *DecisionMaker) decideConsensus(
	ctx context.Context,
	attributes []string,
	subject any,
) (bool, []*Reason, error) {
	var grant int
	var deny int

	var reasons []*Reason
	for _, voter := range maker.voters {
		result, voterReasons, err := vote(voter, ctx, attributes, subject)
		if len(voterReasons) > 0 {
			reasons = append(reasons, voterReasons...)
		}

		if err != nil {
			return false, reasons, err
		}

		switch result {
		case AccessGranted:
			grant++
		case AccessDenied:
			deny++
		case AccessAbstain:
		}
	}

	if grant > deny {
		return true, reasons, nil
	}

	if deny > grant {
		return false, reasons, nil
	}

	if grant > 0 {
		return maker.allowIfEqualGrantedDeniedDecisions, reasons, nil
	}

	return maker.allowIfAllAbstainDecisions, reasons, nil
}

// Grants access if only grant (or abstain) votes were received.
//
// If all voters abstained from voting, the decision will be based on the allowIfAllAbstainDecisions property value
// (defaults to false).
func (maker *DecisionMaker) decideUnanimous(
	ctx context.Context,
	attributes []string,
	subject any,
) (bool, []*Reason, error) {
	var grant int

	var reasons []*Reason
	for _, voter := range maker.voters {
		voterGrant, voterReasons, denied, err := unanimousVoterResult(ctx, voter, attributes, subject)
		if len(voterReasons) > 0 {
			reasons = append(reasons, voterReasons...)
		}

		if err != nil {
			return false, reasons, err
		}

		if denied {
			return false, reasons, nil
		}

		grant += voterGrant
	}

	if grant > 0 {
		return true, reasons, nil
	}

	return maker.allowIfAllAbstainDecisions, reasons, nil
}

// unanimousVoterResult evaluates a single voter against every attribute, one at a time, so that a denial on any
// attribute is detected independently of the others.
func unanimousVoterResult(
	ctx context.Context,
	voter Voter,
	attributes []string,
	subject any,
) (int, []*Reason, bool, error) {
	var grant int

	var reasons []*Reason
	for _, attribute := range attributes {
		result, voterReasons, err := vote(voter, ctx, []string{attribute}, subject)
		if len(voterReasons) > 0 {
			reasons = append(reasons, voterReasons...)
		}

		if err != nil {
			return grant, reasons, false, err
		}

		switch result {
		case AccessGranted:
			grant++
		case AccessDenied:
			return grant, reasons, true, nil
		case AccessAbstain:
		}
	}

	return grant, reasons, false, nil
}
