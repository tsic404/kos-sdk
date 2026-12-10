package localcheck_test

import (
	"slices"
	"testing"

	"github.com/tsic404/kos-sdk/internal/sdktest"
	"github.com/tsic404/kos-sdk/localcheck"
)

// SDK-TC-7 covers the local consistency entry: running the suite's case set,
// listing the failed and not-run cases, and treating a run over a case set whose
// digest differs from the released one as incomparable (SDK-AC-6).

func runSuite(t *testing.T, set localcheck.CaseSet, released localcheck.Digest) localcheck.Report {
	t.Helper()
	report, err := localcheck.Run(set, released)
	if err != nil {
		t.Fatalf("run the case set: %v", err)
	}
	return report
}

func caseIDs(cases []localcheck.CaseResult) []string {
	found := make([]string, 0, len(cases))
	for _, one := range cases {
		found = append(found, one.ID)
	}
	return found
}

func findCase(t *testing.T, cases []localcheck.CaseResult, id string) localcheck.CaseResult {
	t.Helper()
	for _, one := range cases {
		if one.ID == id {
			return one
		}
	}
	t.Fatalf("case %s is not in the report", id)
	return localcheck.CaseResult{}
}

// withCriterion returns a copy of set with one case's criterion version changed,
// the way a suite edit moves a case away from the released version.
func withCriterion(set localcheck.CaseSet, id, criterion string) localcheck.CaseSet {
	altered := localcheck.CaseSet{Cases: append([]localcheck.Case(nil), set.Cases...)}
	for index := range altered.Cases {
		if altered.Cases[index].ID == id {
			altered.Cases[index].Criterion = criterion
		}
	}
	return altered
}

func TestRun__lists_failed_cases_and_keeps_results(t *testing.T) {
	set := sdktest.SuiteCaseSet(map[string]localcheck.Outcome{
		"CONF-TC-3": {Status: localcheck.StatusFailed, Detail: "asset digest changed after packing"},
	})
	report := runSuite(t, set, set.Digest())

	if got := caseIDs(report.Failed); !slices.Equal(got, []string{"CONF-TC-3"}) {
		t.Fatalf("failed cases = %v, want [CONF-TC-3]", got)
	}
	if detail := findCase(t, report.Failed, "CONF-TC-3").Detail; detail != "asset digest changed after packing" {
		t.Fatalf("failed case detail = %q, want the difference the case observed", detail)
	}
	if slices.Contains(caseIDs(report.Passed), "CONF-TC-3") {
		t.Fatal("the failed case is counted as passed")
	}
	if len(report.Cases) != len(set.Cases) {
		t.Fatalf("report carries %d cases, want %d: one failure stopped the run", len(report.Cases), len(set.Cases))
	}
	if report.Conclusion != localcheck.ConclusionFailed {
		t.Fatalf("conclusion = %q, want %q", report.Conclusion, localcheck.ConclusionFailed)
	}
}

func TestRun__digest_mismatch_is_incomparable(t *testing.T) {
	released := sdktest.SuiteCaseSet(nil).Digest()
	altered := withCriterion(sdktest.SuiteCaseSet(nil), "CONF-TC-3", "2")

	report := runSuite(t, altered, released)

	if report.Conclusion != localcheck.ConclusionIncomparable {
		t.Fatalf("conclusion = %q, want %q: every case passed but the digest differs from the release",
			report.Conclusion, localcheck.ConclusionIncomparable)
	}
	if len(report.Failed) != 0 || len(report.NotRun) != 0 {
		t.Fatalf("report carries %d failed and %d not-run cases, want none",
			len(report.Failed), len(report.NotRun))
	}
	if report.Digest == report.Released {
		t.Fatalf("both digests are %s, want the run digest and the released digest apart", report.Digest)
	}
	if report.Released != released {
		t.Fatalf("released digest = %s, want %s", report.Released, released)
	}
}

func TestRun__not_run_cases_are_not_counted_as_passed(t *testing.T) {
	set := sdktest.SuiteCaseSet(map[string]localcheck.Outcome{
		"CONF-TC-4": {Status: localcheck.StatusNotRun, Detail: "no installed app on this machine"},
	})
	report := runSuite(t, set, set.Digest())

	if got := caseIDs(report.NotRun); !slices.Equal(got, []string{"CONF-TC-4"}) {
		t.Fatalf("not-run cases = %v, want [CONF-TC-4]", got)
	}
	if slices.Contains(caseIDs(report.Passed), "CONF-TC-4") {
		t.Fatal("the case that did not run is counted as passed")
	}
	if len(report.Failed) != 0 {
		t.Fatalf("failed cases = %v, want none: a case that did not run is not a failure", caseIDs(report.Failed))
	}
	if report.Conclusion != localcheck.ConclusionFailed {
		t.Fatalf("conclusion = %q, want %q", report.Conclusion, localcheck.ConclusionFailed)
	}
}

func TestRun__incomparable_outranks_failure(t *testing.T) {
	set := sdktest.SuiteCaseSet(map[string]localcheck.Outcome{
		"CONF-TC-3": {Status: localcheck.StatusFailed, Detail: "asset digest changed after packing"},
	})
	altered := withCriterion(set, "CONF-TC-2", "2")

	report := runSuite(t, altered, set.Digest())

	if report.Conclusion != localcheck.ConclusionIncomparable {
		t.Fatalf("conclusion = %q, want %q: a run off the released case set is neither a pass nor a failure",
			report.Conclusion, localcheck.ConclusionIncomparable)
	}
	if got := caseIDs(report.Failed); !slices.Equal(got, []string{"CONF-TC-3"}) {
		t.Fatalf("failed cases = %v, want [CONF-TC-3]: the case results stay readable", got)
	}
}

func TestReport__keeps_group_order_and_attribution(t *testing.T) {
	set := sdktest.SuiteCaseSet(nil)
	report := runSuite(t, set, set.Digest())

	want := []localcheck.Group{
		localcheck.GroupCapability,
		localcheck.GroupProvider,
		localcheck.GroupExtension,
		localcheck.GroupApp,
	}
	got := make([]localcheck.Group, 0, len(report.Cases))
	for _, one := range report.Cases {
		got = append(got, one.Group)
		if len(one.Contracts) == 0 {
			t.Fatalf("case %s carries no contract attribution", one.ID)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("report groups = %v, want %v", got, want)
	}
}

func TestRun__same_set_yields_the_same_digest(t *testing.T) {
	first := sdktest.SuiteCaseSet(nil)
	second := sdktest.SuiteCaseSet(nil)

	if first.Digest() != second.Digest() {
		t.Fatalf("digests differ: %s and %s", first.Digest(), second.Digest())
	}
	report := runSuite(t, second, first.Digest())
	if report.Conclusion != localcheck.ConclusionPassed {
		t.Fatalf("conclusion = %q, want %q: every case passed against the released digest",
			report.Conclusion, localcheck.ConclusionPassed)
	}
}
