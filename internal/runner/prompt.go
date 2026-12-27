package runner

import (
	"fmt"
	"strings"

	"fractal-runner/internal/tree"
)

// BuildPrompt constructs the deterministic initial prompt for a oneshot worker.
func BuildPrompt(ancestors []*tree.Node, siblingSummaries []string, node *tree.Node) string {
	var b strings.Builder

	b.WriteString("## System Rules\n")
	b.WriteString("- Work strictly within your assigned workspace.\n")
	b.WriteString("- Do NOT run git commit, git checkout, or git merge; the orchestrator manages branches and worktrees.\n")
	b.WriteString("- If requirements are ambiguous or any stop_if condition applies, do NOT guess: write your question to `WAITING_HUMAN.md` in your task directory and exit immediately.\n")
	b.WriteString(fmt.Sprintf("- Task metadata directory: %s\n\n", node.Path))

	if len(ancestors) > 0 {
		b.WriteString("## Ancestor Goals\n")
		for i, anc := range ancestors {
			b.WriteString(fmt.Sprintf("%d. [%s] %s\n", i+1, anc.Name, anc.Goal))
		}
		b.WriteString("\n")
	}

	if len(siblingSummaries) > 0 {
		b.WriteString("## Completed Sibling Summaries\n")
		for _, s := range siblingSummaries {
			b.WriteString(s)
			b.WriteString("\n---\n")
		}
		b.WriteString("\n")
	}

	b.WriteString(fmt.Sprintf("## Current Task (%s)\n", node.ID))
	b.WriteString(fmt.Sprintf("- Role: %s\n", node.Role))
	b.WriteString(fmt.Sprintf("- Environment Mode: %s (key: %s)\n", node.Config.Environment.Mode, node.ResolvedEnvKey))
	b.WriteString(fmt.Sprintf("- Goal: %s\n", node.Goal))

	if len(node.Config.Scope.AllowedPaths) > 0 {
		b.WriteString("- Allowed Paths: " + strings.Join(node.Config.Scope.AllowedPaths, ", ") + "\n")
	}
	if len(node.Config.Scope.ForbiddenPaths) > 0 {
		b.WriteString("- Forbidden Paths: " + strings.Join(node.Config.Scope.ForbiddenPaths, ", ") + "\n")
	}
	if len(node.Config.Spec.Constraints) > 0 {
		b.WriteString("- Constraints:\n")
		for _, c := range node.Config.Spec.Constraints {
			b.WriteString("  - " + c + "\n")
		}
	}
	if len(node.Config.Escalation.StopIf) > 0 {
		b.WriteString("- Stop If:\n")
		for _, s := range node.Config.Escalation.StopIf {
			b.WriteString("  - " + s + "\n")
		}
	}
	if len(node.Config.Verification.Commands) > 0 {
		b.WriteString("- Verification Commands:\n")
		for _, cmd := range node.Config.Verification.Commands {
			b.WriteString("  - `" + cmd + "`\n")
		}
	}

	if node.ContextHistory != "" {
		b.WriteString("\n## Human Context History (SSOT)\n")
		b.WriteString(node.ContextHistory)
		b.WriteString("\n")
	}

	if node.ChatHistory != "" {
		b.WriteString("\n## Chat History (CHAT.md)\n")
		b.WriteString(node.ChatHistory)
		b.WriteString("\n")
	}

	return b.String()
}
