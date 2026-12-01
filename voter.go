package kettei

import (
	"context"
	"fmt"
)

type (
	// Access is the outcome of a single Voter's vote on an attribute.
	Access int

	// Voter decides whether a subject grants, denies, or abstains from voting on a given attribute.
	Voter interface {
		Support(attribute string, subject any) bool
		VoteOnAttribute(ctx context.Context, attribute string, subject any) (bool, string, error)
	}
)

// Possible outcomes of a Voter's vote.
const (
	AccessGranted Access = 1
	AccessAbstain Access = 0
	AccessDenied  Access = -1
)

func vote(voter Voter, ctx context.Context, attributes []string, subject any) (Access, []*Reason, error) {
	vote := AccessAbstain

	var reasons []*Reason
	for _, attribute := range attributes {
		if !voter.Support(attribute, subject) {
			continue
		}

		vote = AccessDenied

		result, reasonMessage, err := voter.VoteOnAttribute(ctx, attribute, subject)
		if reasonMessage != "" {
			reason := Reason{
				Reason:    reasonMessage,
				Attribute: attribute,
				Voter:     voter,
			}

			reasons = append(reasons, &reason)
		}

		if err != nil {
			return vote, reasons, fmt.Errorf("voter %T failed to vote on attribute %q: %w", voter, attribute, err)
		}

		if result {
			vote = AccessGranted
		}
	}

	return vote, reasons, nil
}
