package constraint

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrNotFound = errors.New("constraint not found")
	ErrInvalid  = errors.New("invalid constraint")
)

type RuleType string

const (
	RuleSectionOccupancy RuleType = "section_occupancy"
	RuleHeadway          RuleType = "headway"
	RulePlatformCapacity RuleType = "platform_capacity"
	RuleDirection        RuleType = "direction"
	RuleResourceWindow   RuleType = "resource_window"
)

type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

type Rule struct {
	ID             string         `json:"id"`
	VersionID      string         `json:"version_id"`
	Name           string         `json:"name"`
	Type           RuleType       `json:"type"`
	Severity       Severity       `json:"severity"`
	Enabled        bool           `json:"enabled"`
	Threshold      int            `json:"threshold"`
	ResourceFilter []string       `json:"resource_filter,omitempty"`
	Parameters     map[string]int `json:"parameters,omitempty"`
	CreatedAt      time.Time      `json:"created_at"`
	UpdatedAt      time.Time      `json:"updated_at"`
}

type Repository interface {
	CreateRule(context.Context, Rule) (Rule, error)
	GetRule(context.Context, string) (Rule, error)
	ListRules(context.Context, string) ([]Rule, error)
	UpdateRule(context.Context, Rule) error
}

func (kind RuleType) Valid() bool {
	switch kind {
	case RuleSectionOccupancy, RuleHeadway, RulePlatformCapacity, RuleDirection, RuleResourceWindow:
		return true
	default:
		return false
	}
}

func (severity Severity) Valid() bool {
	return severity == SeverityInfo || severity == SeverityWarning || severity == SeverityCritical
}

func Validate(rule Rule) error {
	if rule.VersionID == "" || strings.TrimSpace(rule.Name) == "" {
		return fmt.Errorf("%w: version and name are required", ErrInvalid)
	}
	if !rule.Type.Valid() {
		return fmt.Errorf("%w: unsupported rule type %q", ErrInvalid, rule.Type)
	}
	if !rule.Severity.Valid() {
		return fmt.Errorf("%w: unsupported severity %q", ErrInvalid, rule.Severity)
	}
	if rule.Threshold < 0 || rule.Threshold > 86400 {
		return fmt.Errorf("%w: threshold must be between 0 and 86400", ErrInvalid)
	}
	for _, resource := range rule.ResourceFilter {
		if strings.TrimSpace(resource) == "" {
			return fmt.Errorf("%w: resource filter cannot contain blanks", ErrInvalid)
		}
	}
	return nil
}

func AppliesTo(rule Rule, resourceID string) bool {
	if len(rule.ResourceFilter) == 0 {
		return true
	}
	for _, candidate := range rule.ResourceFilter {
		if candidate == resourceID {
			return true
		}
	}
	return false
}

func SortRules(rules []Rule) {
	severityWeight := map[Severity]int{SeverityCritical: 0, SeverityWarning: 1, SeverityInfo: 2}
	sort.Slice(rules, func(i, j int) bool {
		if severityWeight[rules[i].Severity] == severityWeight[rules[j].Severity] {
			return rules[i].Name < rules[j].Name
		}
		return severityWeight[rules[i].Severity] < severityWeight[rules[j].Severity]
	})
}
