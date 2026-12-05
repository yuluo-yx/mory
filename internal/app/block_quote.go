package app

import "github.com/yuluo-yx/mory/internal/blocks"

func (a *app) quoteActive() bool {
	if a.doc == nil {
		return false
	}
	if s := a.blockEditor; s != nil {
		for node, _ := s.doc.Parent(s.active); node != nil; node, _ = s.doc.Parent(node.ID) {
			if node.Kind == "blockquote" {
				return true
			}
		}
	}
	return a.doc.Formatting().Paragraph.Quote
}

func (a *app) toggleQuote() {
	if a.current == nil || a.mode != "Write" || a.doc == nil {
		return
	}
	s := a.blockEditor
	if s == nil {
		a.doc.ToggleQuote()
		return
	}
	a.captureBlocks()
	n := s.doc.Find(s.active)
	if n == nil || !blocks.IsText(n) {
		return
	}
	// Quotes in a block document are containers. Keep their formatting out of
	// the child text field, whose next capture would otherwise wrap it again.
	branch := n
	parent, at := s.doc.Parent(branch.ID)
	for parent != nil && parent.Kind != "blockquote" && parent != s.doc.Root {
		branch = parent
		parent, at = s.doc.Parent(branch.ID)
	}
	if parent != nil && parent.Kind == "blockquote" {
		quote := parent
		outer, index := s.doc.Parent(quote.ID)
		var replacement []*blocks.Node
		// Split a shared quote around the selected branch, preserving both its
		// siblings and legitimate nested quote containers in those siblings.
		part := func(children []*blocks.Node) {
			if len(children) == 0 {
				return
			}
			wrapper := blocks.New("blockquote", children...)
			for key, value := range quote.Attrs {
				wrapper.Set(key, value)
			}
			replacement = append(replacement, wrapper)
		}
		part(quote.Children[:at])
		replacement = append(replacement, branch)
		part(quote.Children[at+1:])
		if a.fail(s.doc.Splice(outer.ID, index, 1, replacement...)) {
			return
		}
	} else {
		parent, at = s.doc.Parent(n.ID)
		if parent == nil || a.fail(s.doc.Splice(parent.ID, at, 1, blocks.New("blockquote", n))) {
			return
		}
	}
	if field := s.fields[n.ID]; field != nil {
		field.restoreFocus = true
	}
	a.captureBlocks()
}
