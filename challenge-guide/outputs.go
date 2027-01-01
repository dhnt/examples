package challengeguide

import "path/filepath"

// PDFOnly preserves the legacy post contract unless the rules explicitly ask
// for a PDF without any post, code, demo, tags or required post sections.
func PDFOnly(rules *RulesDoc, promptID string) bool {
	p, ok := rules.FindPrompt(promptID)
	if !ok && len(rules.Prompts) == 1 {
		p = &rules.Prompts[0]
	}
	return p != nil && sliceContains(p.Needs, "pdf") && !sliceContains(p.Needs, "post") && !sliceContains(p.Needs, "public_code") && !sliceContains(p.Needs, "demo") && len(p.Tags) == 0 && len(p.RequiredSections) == 0
}

func entryPrimaryPath(st *StateDoc) string {
	rules, err := LoadRules(st.RulesPath)
	if err == nil && PDFOnly(rules, st.PromptID) {
		return filepath.Join(st.EntryDir, "entry.pdf")
	}
	return filepath.Join(st.EntryDir, "post.md")
}

func submissionReference(s SubmissionState) string {
	if s.PublishedURL != "" {
		return s.PublishedURL
	}
	return s.ReceiptFile
}
