package kernel

import "testing"

// TestOverlayOfReturnsInnermostGroup pins the group stamping: every node of a
// Pos subtree returns that subtree's group, a nested Pos subtree gets its own
// (inner) group, and regular-flow nodes return nil.
func TestOverlayOfReturnsInnermostGroup(t *testing.T) {
	root := &Node{ID: "root", Flow: FlowStack, Children: []Node{
		{ID: "flow"},
		{ID: "outer", Pos: &Pos{X: 0, Y: 0}, Size: Size{Width: 8, Height: 4}, Flow: FlowStack,
			Children: []Node{
				{ID: "outer-child"},
				{ID: "inner", Pos: &Pos{X: 1, Y: 1}, Size: Size{Width: 4, Height: 2}, Flow: FlowStack,
					Children: []Node{{ID: "deep"}}},
			}},
	}}
	f := Layout(root, 10, 6)

	if got := f.OverlayOf("root"); got != nil {
		t.Fatalf("OverlayOf(root) = %p, want nil (regular flow)", got)
	}
	if got := f.OverlayOf("flow"); got != nil {
		t.Fatalf("OverlayOf(flow) = %p, want nil (regular flow)", got)
	}
	if f.Group() != nil {
		t.Fatalf("root frame group = %p, want nil", f.Group())
	}

	outer := f.OverlayOf("outer")
	if outer == nil {
		t.Fatal("OverlayOf(outer) = nil, want the outer pos group")
	}
	if got := f.OverlayOf("outer-child"); got != outer {
		t.Fatalf("OverlayOf(outer-child) = %p, want the outer group %p", got, outer)
	}
	inner := f.OverlayOf("inner")
	if inner == nil {
		t.Fatal("OverlayOf(inner) = nil, want the inner pos group")
	}
	if inner == outer {
		t.Fatal("nested pos reused the outer group, want the innermost group")
	}
	if got := f.OverlayOf("deep"); got != inner {
		t.Fatalf("OverlayOf(deep) = %p, want the inner group %p", got, inner)
	}

	if len(f.OverlayFrames) != 1 {
		t.Fatalf("OverlayFrames = %d, want 1 (outer)", len(f.OverlayFrames))
	}
	if got := f.OverlayFrames[0].Group(); got != outer {
		t.Fatalf("outer frame Group = %p, want %p", got, outer)
	}
	if len(f.OverlayFrames[0].OverlayFrames) != 1 {
		t.Fatalf("nested OverlayFrames = %d, want 1 (inner)", len(f.OverlayFrames[0].OverlayFrames))
	}
	if got := f.OverlayFrames[0].OverlayFrames[0].Group(); got != inner {
		t.Fatalf("inner frame Group = %p, want %p", got, inner)
	}
}
