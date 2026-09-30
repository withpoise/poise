package stele

// UiReportSection is the UI part of a verification report: every selected
// UI scope with its approval and verdict and its required captures.
type UiReportSection struct {
	Verdict string          `json:"verdict"`
	Scopes  []UiReportScope `json:"scopes"`
}

// UiReportScope is one UI scope of a report.
type UiReportScope struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Target   string            `json:"target,omitempty"`
	Approval string            `json:"approval"`
	Verdict  string            `json:"verdict"`
	Captures []UiReportCapture `json:"captures"`
	// DesignCoverage is the scope's design coverage without thumbnails.
	DesignCoverage *UiDesignCoverage `json:"designCoverage,omitempty"`
}

// UiReportCapture is one required capture of a report with its state and,
// when it is not passed, why.
type UiReportCapture struct {
	ID       string      `json:"id"`
	Member   string      `json:"member"`
	Variant  string      `json:"variant"`
	Kind     string      `json:"kind"`
	State    string      `json:"state"`
	Reason   string      `json:"reason,omitempty"`
	Findings []UiFinding `json:"findings,omitempty"`
	// References maps each reference role, such as expected or actual, to
	// its workspace-relative path.
	References map[string]string `json:"references,omitempty"`
}

// foldUIVerdict adds the UI verdict to a report's verdicts. In the
// implementation stage a failed capture fails the overall verdict, and any
// other UI verdict than passed keeps a passing one incomplete. Linkage and
// execution never change.
//
// @implements req.verify.27a52b8cfbd6
func foldUIVerdict(verdicts ReportVerdicts, mode, ui string) ReportVerdicts {
	verdicts.UI = ui
	switch {
	case mode == "proposal":
	case ui == "failed":
		verdicts.Overall = "fail"
	case verdicts.Overall == "pass" && ui != "passed":
		verdicts.Overall = "incomplete"
	}
	return verdicts
}

// foldUIReport adds the UI section and verdicts to a report, and folds the
// UI verdict of every target with UI scopes into that target's verdicts.
// Each scope carries its design coverage without thumbnails.
//
// @implements req.designcoverage.b1c072b65888
func foldUIReport(report *Report, model *uiModel, mode string) {
	section := &UiReportSection{Verdict: model.verdict(""), Scopes: []UiReportScope{}}
	for _, state := range model.selectedScopes() {
		scope := UiReportScope{
			ID: state.scope.ID, Kind: state.scope.Kind, Target: state.scope.Target, Approval: state.approval,
			Verdict: state.verdict(), Captures: []UiReportCapture{},
		}
		coverage := withoutCoverageThumbnails(designCoverage(state, model.config,
			choose(mode == "implementation", reviewPhaseImplementation, reviewPhasePlan), nil))
		scope.DesignCoverage = &coverage
		for _, capture := range state.captures {
			scope.Captures = append(scope.Captures, UiReportCapture{
				ID: capture.capture.ID, Member: capture.capture.Member, Variant: capture.capture.Variant,
				Kind: capture.capture.Kind, State: capture.state, Reason: captureReason(capture),
				Findings: capture.findings, References: captureReferences(capture.result),
			})
		}
		section.Scopes = append(section.Scopes, scope)
		if verdicts, targeted := report.Targets[state.scope.Target]; targeted {
			report.Targets[state.scope.Target] = foldUIVerdict(verdicts, mode, model.verdict(state.scope.Target))
		}
	}
	report.UI = section
	report.Verdicts = foldUIVerdict(report.Verdicts, mode, section.Verdict)
	report.Verdict = report.Verdicts.Overall
}

// captureReason is the provider's reason for an unavailable capture.
func captureReason(capture uiCaptureState) string {
	if capture.state == "unavailable" {
		return capture.result.Reason
	}
	return ""
}

// captureReferences maps a result's reference roles to their paths.
func captureReferences(result *UiStoredCapture) map[string]string {
	if result == nil {
		return nil
	}
	references := make(map[string]string)
	for _, reference := range result.mediaRoles() {
		if reference.media != nil {
			references[reference.role] = reference.media.Ref
		}
	}
	return references
}
