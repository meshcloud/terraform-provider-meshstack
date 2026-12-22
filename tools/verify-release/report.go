package main

import (
	"fmt"
	"strings"
)

type status string

const (
	statusPass status = "PASS"
	statusSkip status = "SKIP"
	statusFail status = "FAIL"
)

type outcome struct {
	check  string
	status status
	detail string
	log    string
}

// reporter prints one line per check, as GitHub workflow commands when actions is set.
type reporter struct {
	actions  bool
	outcomes []outcome
}

func (r *reporter) pass(check, detail string) {
	r.record(outcome{check: check, status: statusPass, detail: detail})
}

func (r *reporter) skip(check, detail, log string) {
	r.record(outcome{check: check, status: statusSkip, detail: detail, log: log})
}

func (r *reporter) fail(check, detail, log string) {
	r.record(outcome{check: check, status: statusFail, detail: detail, log: log})
}

func (r *reporter) record(o outcome) {
	r.outcomes = append(r.outcomes, o)
	line := string(o.status) + "  " + o.detail
	switch {
	case !r.actions || o.status == statusPass:
		fmt.Println(line)
	case o.status == statusSkip:
		fmt.Println(workflowCommand("notice", o.check, line))
	default:
		fmt.Println(workflowCommand("error", o.check, line))
	}
	switch {
	case o.log == "":
	case r.actions:
		fmt.Printf("::group::%s\n%s\n::endgroup::\n", o.check, strings.TrimRight(o.log, "\n"))
	case o.status == statusFail:
		fmt.Println(strings.TrimRight(o.log, "\n"))
	}
}

func (r *reporter) count(s status) int {
	n := 0
	for _, o := range r.outcomes {
		if o.status == s {
			n++
		}
	}
	return n
}

func (r *reporter) result(tag string) string {
	switch {
	case r.count(statusFail) > 0:
		return fmt.Sprintf("%d check(s) failed for %s.", r.count(statusFail), tag)
	case r.count(statusSkip) > 0:
		return fmt.Sprintf("All checks passed for %s, except the attestations that a release up to %s does not have.", tag, lastUnattested)
	default:
		return fmt.Sprintf("All checks passed for %s.", tag)
	}
}

func (r *reporter) finish(tag string) {
	result := r.result(tag)
	switch {
	case !r.actions:
		fmt.Println(result)
	case r.count(statusFail) > 0:
		fmt.Println(workflowCommand("error", "Verify release "+tag, result))
	default:
		fmt.Println(workflowCommand("notice", "Verify release "+tag, result))
	}
}

func (r *reporter) summary(tag string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Verify release %s\n\n", tag)
	fmt.Fprintf(&b, "[%s %s](https://github.com/%s/releases/tag/%s)\n\n", repository, tag, repository, tag)
	b.WriteString("| Check | Result | Detail |\n| --- | --- | --- |\n")
	cell := strings.NewReplacer("|", `\|`, "\r", " ", "\n", " ")
	for _, o := range r.outcomes {
		fmt.Fprintf(&b, "| %s | %s | %s |\n", cell.Replace(o.check), o.status, cell.Replace(o.detail))
	}
	fmt.Fprintf(&b, "\n**%s**\n", r.result(tag))
	return b.String()
}

func workflowCommand(level, title, message string) string {
	data := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A")
	property := strings.NewReplacer("%", "%25", "\r", "%0D", "\n", "%0A", ":", "%3A", ",", "%2C")
	return "::" + level + " title=" + property.Replace(title) + "::" + data.Replace(message)
}
