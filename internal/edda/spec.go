// Package edda translates an Edda specification (HCL) into TLA+.
// PROPOSAL.md sections 5 and 6 give the design.
package edda

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclparse"
	"github.com/hashicorp/hcl/v2/hclsyntax"
	"github.com/zclconf/go-cty/cty"
)

// Spec is the Spec AST. The expressions in it are already in TLA+.
type Spec struct {
	Module    string
	File      string // base name of the source, for reference comments
	ConstLine int
	Consts    []Assign // constant definitions, in source order
	StateLine int
	Vars      []Assign // initial values, in source order
	Blocks    []Block  // steps, invariants and constraints, in source order
}

type Assign struct {
	Name string
	TLA  string
}

type Block struct {
	Kind    string // "step", "invariant" or "constraint"
	Label   string // step name or invariant sentence
	Name    string // TLA+ definition name
	Line    int
	ForEach string   // step only
	When    string   // step only
	After   []Assign // step only
	Check   string   // invariant and constraint only
	Uses    []string // variables that Check reads, for the failure line
}

var ident = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

var schema = &hcl.BodySchema{Blocks: []hcl.BlockHeaderSchema{
	{Type: "const"},
	{Type: "state"},
	{Type: "step", LabelNames: []string{"name"}},
	{Type: "invariant", LabelNames: []string{"sentence"}},
	{Type: "constraint"},
}}

// Parse reads the source and does the static checks of PROPOSAL.md section 5.3.
func Parse(p *hclparse.Parser, src []byte, filename string) (*Spec, hcl.Diagnostics) {
	f, diags := p.ParseHCL(src, filename)
	if diags.HasErrors() {
		return nil, diags
	}
	content, diags := f.Body.Content(schema)
	base := filepath.Base(filename)
	s := &Spec{File: base, Module: strings.TrimSuffix(base, filepath.Ext(base))}
	if !ident.MatchString(s.Module) {
		diags = append(diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: "Incorrect file name",
			Detail: fmt.Sprintf("The file name %q must be a TLA+ module name. Use letters, digits and _ only.", base)})
	}
	t := &translator{src: src, names: map[string]bool{"Init": true, "Next": true, "Spec": true, "vars": true, "each": true}}

	// Read the const block first, because state and all other blocks can refer to its constants.
	for _, b := range content.Blocks.OfType("const") {
		if s.ConstLine != 0 {
			t.errorf(b.DefRange, "Two const blocks", "There is only one const block. Put all constants in one const block.")
			continue
		}
		s.ConstLine = b.DefRange.Start.Line
		t.inConst = true
		attrs, d := b.Body.JustAttributes()
		t.diags = append(t.diags, d...)
		for _, a := range sorted(attrs) {
			s.Consts = append(s.Consts, Assign{a.Name, t.expr(a.Expr.(hclsyntax.Expression))})
		}
		t.inConst = false
		for _, a := range sorted(attrs) {
			t.consts = append(t.consts, a.Name)
			t.define(a.Name, a.NameRange)
		}
	}

	// Read the state block next, because all other blocks refer to its variables.
	for _, b := range content.Blocks.OfType("state") {
		if s.StateLine != 0 {
			t.errorf(b.DefRange, "Two state blocks", "There is only one initial state. Put all variables in one state block.")
			continue
		}
		s.StateLine = b.DefRange.Start.Line
		attrs, d := b.Body.JustAttributes()
		t.diags = append(t.diags, d...)
		for _, a := range sorted(attrs) {
			// An initial value is a constant, so the translator knows no variables yet.
			s.Vars = append(s.Vars, Assign{a.Name, t.expr(a.Expr.(hclsyntax.Expression))})
		}
		for _, v := range s.Vars {
			t.vars = append(t.vars, v.Name)
			t.define(v.Name, b.DefRange)
		}
	}
	if len(s.Vars) == 0 {
		t.errorf(f.Body.MissingItemRange(), "No state", "Add a state block with one or more variables.")
		return nil, append(diags, t.diags...)
	}

	steps := 0
	for _, b := range content.Blocks {
		k := Block{Kind: b.Type, Line: b.DefRange.Start.Line}
		switch b.Type {
		case "step":
			steps++
			k.Label, k.Name = b.Labels[0], b.Labels[0]
			t.define(k.Name, b.LabelRanges[0])
			c, d := b.Body.Content(&hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "for_each"}, {Name: "when"}, {Name: "after"}}})
			t.diags = append(t.diags, d...)
			hasForEach := c.Attributes["for_each"] != nil
			if hasForEach {
				k.ForEach = t.expr(c.Attributes["for_each"].Expr.(hclsyntax.Expression))
				t.bound = append(t.bound, "each")
			}
			if a := c.Attributes["when"]; a != nil {
				k.When = t.expr(a.Expr.(hclsyntax.Expression))
			}
			if a := c.Attributes["after"]; a != nil {
				k.After = t.after(a.Expr.(hclsyntax.Expression))
			}
			if hasForEach {
				t.bound = t.bound[:len(t.bound)-1]
			}
		case "invariant":
			k.Label = b.Labels[0]
			if !strings.Contains(strings.TrimSpace(k.Label), " ") {
				t.errorf(b.LabelRanges[0], "Invariant name is not a sentence",
					"Write the rule as a sentence in human language. Example: \"an acknowledged record is durable\".")
			}
			k.Name = camel(k.Label)
			if len(k.Name) > 0 && '0' <= k.Name[0] && k.Name[0] <= '9' {
				k.Name = "Invariant_" + k.Name
			}
			t.define(k.Name, b.LabelRanges[0])
			k.Check, k.Uses = t.check(b)
		case "constraint":
			// shortcut: one constraint block only.
			// TLC accepts more, but v0 has no use for them and they need names.
			// Upgrade when a real specification needs two constraints.
			k.Name = "Constraint"
			if !t.define(k.Name, b.DefRange) {
				continue
			}
			k.Check, _ = t.check(b)
		default:
			continue
		}
		s.Blocks = append(s.Blocks, k)
	}
	if steps == 0 {
		t.errorf(f.Body.MissingItemRange(), "No steps", "Add one or more step blocks.")
	}
	return s, append(diags, t.diags...)
}

type translator struct {
	src     []byte          // the source, to quote an operator in an error
	inConst bool            // true while translating the const block
	consts  []string        // constants from the const block
	vars    []string        // the state variables
	bound   []string        // local names from for_each, for, all, and any
	names   map[string]bool // TLA+ names that are in use
	used    []string        // the variables that the current expression reads
	diags   hcl.Diagnostics
}

func (t *translator) errorf(r hcl.Range, summary, detail string, args ...any) {
	t.diags = append(t.diags, &hcl.Diagnostic{Severity: hcl.DiagError, Summary: summary,
		Detail: fmt.Sprintf(detail, args...), Subject: r.Ptr()})
}

// define reserves a TLA+ name. It returns false if the name is not available.
func (t *translator) define(name string, r hcl.Range) bool {
	switch {
	case !ident.MatchString(name):
		t.errorf(r, "Incorrect name", "%q is not a TLA+ name. Start with a letter, then use letters, digits or _.", name)
	case t.names[name]:
		t.errorf(r, "Name used two times", "The TLA+ output already uses the name %q. Select a different name.", name)
	default:
		t.names[name] = true
		return true
	}
	return false
}

func (t *translator) check(b *hcl.Block) (string, []string) {
	c, d := b.Body.Content(&hcl.BodySchema{Attributes: []hcl.AttributeSchema{{Name: "check", Required: true}}})
	t.diags = append(t.diags, d...)
	if c.Attributes["check"] == nil {
		return "", nil
	}
	t.used = nil
	return t.expr(c.Attributes["check"].Expr.(hclsyntax.Expression)), t.used
}

func (t *translator) after(e hclsyntax.Expression) []Assign {
	obj, ok := e.(*hclsyntax.ObjectConsExpr)
	if !ok {
		t.errorf(e.Range(), "Incorrect after", "Write after as { variable = value }.")
		return nil
	}
	var out []Assign
	for _, item := range obj.Items {
		var name, tla string
		keyExpr := item.KeyExpr
		if k, ok := keyExpr.(*hclsyntax.ObjectConsKeyExpr); ok {
			keyExpr = k.Wrapped
		}
		if idx, ok := keyExpr.(*hclsyntax.IndexExpr); ok {
			col, ok := idx.Collection.(*hclsyntax.ScopeTraversalExpr)
			if !ok || len(col.Traversal) != 1 {
				t.errorf(item.KeyExpr.Range(), "Incorrect after", "Write an indexed update as variable[key] = value.")
				continue
			}
			name = col.Traversal.RootName()
			key := t.expr(idx.Key)
			val := t.expr(item.ValueExpr)
			tla = fmt.Sprintf("[%s EXCEPT ![%s] = %s]", name, key, val)
		} else if st, ok := keyExpr.(*hclsyntax.ScopeTraversalExpr); ok && len(st.Traversal) == 2 {
			ti, ok := st.Traversal[1].(hcl.TraverseIndex)
			key, keyOK := literalKey(ti.Key)
			if !ok || !keyOK {
				t.errorf(item.KeyExpr.Range(), "Incorrect after", "Write an indexed update as variable[key] = value.")
				continue
			}
			name = st.Traversal.RootName()
			val := t.expr(item.ValueExpr)
			tla = fmt.Sprintf("[%s EXCEPT ![%s] = %s]", name, key, val)
		} else {
			name = hcl.ExprAsKeyword(item.KeyExpr)
			tla = t.expr(item.ValueExpr)
		}
		switch {
		case !slices.Contains(t.vars, name):
			t.errorf(item.KeyExpr.Range(), "Unknown variable", "after sets %q, but the state block has no variable with this name.", name)
		case slices.ContainsFunc(out, func(a Assign) bool { return a.Name == name }):
			// shortcut: disallow two indexed updates to the same map in one after block.
			// TLA+ [m EXCEPT ![k1] = v1, ![k2] = v2] applies sequentially when k1 = k2, which breaks PROPOSAL.md section 4.8.
			// A step cannot update two different keys of the same map at once.
			// Upgrade when a real specification needs two distinct map keys updated in one step.
			t.errorf(item.KeyExpr.Range(), "Variable set two times", "after sets %q two times. A step gives one value to each variable.", name)
		}
		out = append(out, Assign{name, tla})
	}
	return out
}

func (t *translator) pushBound(name string, r hcl.Range) {
	switch {
	case !ident.MatchString(name):
		t.errorf(r, "Incorrect name", "%q is not a TLA+ name. Start with a letter, then use letters, digits or _.", name)
	case slices.Contains(t.vars, name) || slices.Contains(t.consts, name) || slices.Contains(t.bound, name) || name == "each":
		t.errorf(r, "Name used two times", "%q already names a variable, constant, or bound name. Select a different name.", name)
	}
	t.bound = append(t.bound, name)
}

func (t *translator) popBound() {
	t.bound = t.bound[:len(t.bound)-1]
}

func (t *translator) quantifier(e *hclsyntax.FunctionCallExpr) string {
	if len(e.Args) != 1 {
		t.errorf(e.Range(), "Incorrect "+e.Name, "Write %s as %s([for n in S : condition]).", e.Name, e.Name)
		return ""
	}
	fe, ok := e.Args[0].(*hclsyntax.ForExpr)
	if !ok || fe.KeyExpr != nil || fe.KeyVar != "" || fe.CondExpr != nil {
		t.errorf(e.Range(), "Incorrect "+e.Name, "Write %s as %s([for n in S : condition]).", e.Name, e.Name)
		return ""
	}
	coll := t.expr(fe.CollExpr)
	t.pushBound(fe.ValVar, fe.OpenRange)
	body := t.expr(fe.ValExpr)
	t.popBound()
	op := `\A`
	if e.Name == "any" {
		op = `\E`
	}
	return fmt.Sprintf(`%s %s \in %s : %s`, op, fe.ValVar, coll, body)
}

var binaryOps = map[*hclsyntax.Operation]string{
	hclsyntax.OpAdd:                "+",
	hclsyntax.OpLessThan:           "<",
	hclsyntax.OpGreaterThan:        ">",
	hclsyntax.OpLessThanOrEqual:    "<=",
	hclsyntax.OpGreaterThanOrEqual: ">=",
	hclsyntax.OpEqual:              "=",
	hclsyntax.OpNotEqual:           "#",
	hclsyntax.OpLogicalAnd:         `/\`,
	hclsyntax.OpLogicalOr:          `\/`,
}

var functions = map[string]struct {
	args int
	tla  string
}{
	"length": {1, "Len(%s)"},
	"append": {2, "Append(%s, %s)"},
	"concat": {2, `%s \o %s`},
}

func isComparison(op *hclsyntax.Operation) bool {
	switch op {
	case hclsyntax.OpLessThan, hclsyntax.OpGreaterThan,
		hclsyntax.OpLessThanOrEqual, hclsyntax.OpGreaterThanOrEqual,
		hclsyntax.OpEqual, hclsyntax.OpNotEqual:
		return true
	}
	return false
}

func isQuantifier(e hclsyntax.Expression) bool {
	fc, ok := e.(*hclsyntax.FunctionCallExpr)
	return ok && (fc.Name == "all" || fc.Name == "any")
}

// operand translates one side of a binary operation, adding parentheses where TLA+ precedence differs from HCL.
func (t *translator) operand(parentOp *hclsyntax.Operation, child hclsyntax.Expression) string {
	s := t.expr(child)
	needParens := isQuantifier(child)
	if !needParens {
		switch c := child.(type) {
		case *hclsyntax.BinaryOpExpr:
			switch {
			case parentOp == hclsyntax.OpLogicalAnd && c.Op == hclsyntax.OpLogicalOr:
				needParens = true
			case parentOp == hclsyntax.OpLogicalOr && c.Op == hclsyntax.OpLogicalAnd:
				needParens = true
			case isComparison(parentOp) && isComparison(c.Op):
				needParens = true
			}
		case *hclsyntax.UnaryOpExpr:
			// In TLA+, ~ has lower precedence than = and #, so ~a = b means ~(a = b).
			if c.Op == hclsyntax.OpLogicalNot && isComparison(parentOp) {
				needParens = true
			}
		}
	}
	if needParens {
		return "(" + s + ")"
	}
	return s
}

// expr translates one expression word for word. README.md lists the vocabulary.
func (t *translator) expr(e hclsyntax.Expression) string {
	switch e := e.(type) {
	case *hclsyntax.LiteralValueExpr:
		switch e.Val.Type() {
		case cty.Number:
			if f := e.Val.AsBigFloat(); f.IsInt() && f.Sign() >= 0 {
				return f.Text('f', 0)
			}
		case cty.Bool:
			if e.Val.True() {
				return "TRUE"
			}
			return "FALSE"
		}
	case *hclsyntax.TemplateExpr:
		if s, ok := literalString(e); ok {
			return `"` + s + `"`
		}
	case *hclsyntax.ScopeTraversalExpr:
		if out, ok := t.traversal(e); ok {
			return out
		}
	case *hclsyntax.IndexExpr:
		return t.expr(e.Collection) + "[" + t.expr(e.Key) + "]"
	case *hclsyntax.ForExpr:
		if e.KeyExpr != nil {
			key, ok := e.KeyExpr.(*hclsyntax.ScopeTraversalExpr)
			if e.KeyVar != "" || e.CondExpr != nil || e.Group || !ok || len(key.Traversal) != 1 || key.Traversal.RootName() != e.ValVar {
				t.errorf(e.Range(), "Incorrect map", "Write a map comprehension as { for n in S : n => value }.")
				return ""
			}
			coll := t.expr(e.CollExpr)
			t.pushBound(e.ValVar, e.OpenRange)
			val := t.expr(e.ValExpr)
			t.popBound()
			return fmt.Sprintf(`[%s \in %s |-> %s]`, e.ValVar, coll, val)
		}
	case *hclsyntax.ObjectConsExpr:
		if len(e.Items) == 0 {
			t.errorf(e.Range(), "Empty map", "A map literal must have one or more entries.")
			return ""
		}
		var seen []string
		parts := make([]string, 0, len(e.Items))
		for _, item := range e.Items {
			name := hcl.ExprAsKeyword(item.KeyExpr)
			switch {
			case !ident.MatchString(name):
				t.errorf(item.KeyExpr.Range(), "Incorrect map key", "%q is not a TLA+ name. Start with a letter, then use letters, digits or _.", name)
			case slices.Contains(seen, name):
				t.errorf(item.KeyExpr.Range(), "Map key used two times", "The map already has the key %q. Select a different key.", name)
			}
			seen = append(seen, name)
			parts = append(parts, name+" |-> "+t.expr(item.ValueExpr))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *hclsyntax.TupleConsExpr:
		parts := make([]string, len(e.Exprs))
		for i, x := range e.Exprs {
			parts[i] = t.expr(x)
		}
		return "<<" + strings.Join(parts, ", ") + ">>"
	case *hclsyntax.ParenthesesExpr:
		return "(" + t.expr(e.Expression) + ")"
	case *hclsyntax.UnaryOpExpr:
		if e.Op == hclsyntax.OpLogicalNot {
			val := t.expr(e.Val)
			if isQuantifier(e.Val) {
				return "~(" + val + ")"
			}
			return "~" + val
		}
	case *hclsyntax.BinaryOpExpr:
		if op, ok := binaryOps[e.Op]; ok {
			return t.operand(e.Op, e.LHS) + " " + op + " " + t.operand(e.Op, e.RHS)
		}
		// HCL does not keep the operator symbol, but the source between the operands is the symbol.
		opRange := hcl.Range{Filename: e.SrcRange.Filename, Start: e.LHS.Range().End, End: e.RHS.Range().Start}
		op := strings.TrimSpace(string(opRange.SliceBytes(t.src)))
		t.errorf(opRange, "Word not in the approved vocabulary", "%q is not in the approved vocabulary. Refer to the vocabulary in README.md.", op)
		return ""
	case *hclsyntax.FunctionCallExpr:
		if e.Name == "set" {
			parts := make([]string, len(e.Args))
			for i, x := range e.Args {
				parts[i] = t.expr(x)
			}
			return "{" + strings.Join(parts, ", ") + "}"
		}
		if e.Name == "all" || e.Name == "any" {
			return t.quantifier(e)
		}
		f, ok := functions[e.Name]
		if !ok {
			t.errorf(e.NameRange, "Word not in the approved vocabulary", "%q is not in the approved vocabulary. Refer to the vocabulary in README.md.", e.Name)
			return ""
		}
		if len(e.Args) != f.args {
			t.errorf(e.Range(), "Incorrect number of arguments", "%s must have %d arguments.", e.Name, f.args)
			return ""
		}
		args := make([]any, len(e.Args))
		for i, x := range e.Args {
			args[i] = t.expr(x)
		}
		return fmt.Sprintf(f.tla, args...)
	}
	t.errorf(e.Range(), "Word not in the approved vocabulary", "Edda version 0 cannot translate this expression. Refer to the vocabulary in README.md.")
	return ""
}

// literalKey translates a literal index key (non-negative integer or plain string) into TLA+.
func literalKey(v cty.Value) (string, bool) {
	switch v.Type() {
	case cty.Number:
		if f := v.AsBigFloat(); f.IsInt() && f.Sign() >= 0 {
			return f.Text('f', 0), true
		}
	case cty.String:
		s := v.AsString()
		if !strings.ContainsAny(s, `"\`) {
			return `"` + s + `"`, true
		}
	}
	return "", false
}

// traversal translates a name and any literal index steps such as m["node1"].
func (t *translator) traversal(e *hclsyntax.ScopeTraversalExpr) (string, bool) {
	var b strings.Builder
	name := e.Traversal.RootName()
	for _, step := range e.Traversal[1:] {
		ti, ok := step.(hcl.TraverseIndex)
		if !ok {
			return "", false
		}
		key, ok := literalKey(ti.Key)
		if !ok {
			return "", false
		}
		b.WriteString("[" + key + "]")
	}
	r := e.Traversal[0].SourceRange()
	switch {
	case slices.Contains(t.bound, name) || slices.Contains(t.consts, name):
	case name == "each":
		t.errorf(r, "Incorrect use of each", "%q is valid only inside a step with for_each.", name)
	case t.vars == nil:
		if t.inConst {
			t.errorf(r, "Constant refers to a name", "A value in the const block must be a literal constant.")
		} else {
			t.errorf(r, "Initial value refers to a variable", "An initial value in the state block must be a constant.")
		}
	case !slices.Contains(t.vars, name):
		t.errorf(r, "Unknown variable", "%q is not a variable in the state block.", name)
	case !slices.Contains(t.used, name):
		t.used = append(t.used, name)
	}
	return name + b.String(), true
}

// literalString gives the text of a string without interpolation.
func literalString(e *hclsyntax.TemplateExpr) (string, bool) {
	var b strings.Builder
	for _, p := range e.Parts {
		lit, ok := p.(*hclsyntax.LiteralValueExpr)
		if !ok || lit.Val.Type() != cty.String {
			return "", false
		}
		b.WriteString(lit.Val.AsString())
	}
	// shortcut: refuse " and \ instead of escaping them.
	// The TLA+ output then needs no escape rules, and the MVP strings are plain words.
	// Upgrade when a real specification needs these characters.
	return b.String(), !strings.ContainsAny(b.String(), `"\`)
}

// camel makes a TLA+ name from a sentence: "an acknowledged record" gives AnAcknowledgedRecord.
func camel(sentence string) string {
	words := strings.FieldsFunc(sentence, func(r rune) bool {
		return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9')
	})
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, "")
}

func sorted(attrs hcl.Attributes) []*hcl.Attribute {
	out := make([]*hcl.Attribute, 0, len(attrs))
	for _, a := range attrs {
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b *hcl.Attribute) int { return a.Range.Start.Byte - b.Range.Start.Byte })
	return out
}
