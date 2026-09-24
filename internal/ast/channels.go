package ast

import "sort"

// Local functions in one body see each other. A `channel` may call itself and
// the ones written above it, which needs nothing but ordinary scoping — and it
// may call the ones written *below* it, which needs the set to be found first
// and then treated as one binding. That is what this does.
//
// The rule the rest of the compiler follows from here: a set of `channel`s tied
// together by a call that reads downwards is one binding, written where its
// first member is. It sees what is in scope there, so a `weave` written between
// two of its members is not in it, and both the checker and the code generator
// meet the whole set at that first member.
//
// A `channel` that only calls itself and the ones above it is deliberately not
// in any set. The compiler has always handled those — the checker binds the name
// before inferring the value, and the generator makes an empty closure and fills
// its environment afterwards — so they keep their own position, their own
// generalisation, and every `weave` above them. Nothing that compiled before
// this reads differently after it.

// ChannelGroups finds the sets of `channel` bindings in one body that have to be
// compiled together, and answers each set keyed by every member of it, in source
// order. A binding in no such set is absent from the result.
//
// The sets are the connected components of one relation: a binding calls another
// one written below it. Taken as an undirected relation, since a set has to be
// inferred as a unit whichever way round the call reads, and a mutual pair is
// then just a component that happens to have an edge each way.
func ChannelGroups(binds []*Bind) map[*Bind][]*Bind {
	var chans []*Bind
	byName := map[string]*Bind{}
	order := map[*Bind]int{}
	for _, b := range binds {
		if b.Pat != nil || len(b.Params) == 0 {
			continue // a value, or a binding that takes one apart
		}
		order[b] = len(chans)
		chans = append(chans, b)
		byName[b.Name] = b
	}
	if len(chans) < 2 {
		return nil
	}

	// Union-find over the members, joined by every call that reads downwards.
	parent := make([]int, len(chans))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i, b := range chans {
		for _, dep := range bindRefs(b, byName) {
			j := order[dep]
			if j <= i {
				continue // written above, and so already in scope where it is used
			}
			if ri, rj := find(i), find(j); ri != rj {
				parent[ri] = rj
			}
		}
	}

	members := map[int][]*Bind{}
	for i, b := range chans {
		root := find(i)
		members[root] = append(members[root], b)
	}
	out := map[*Bind][]*Bind{}
	for _, group := range members {
		if len(group) < 2 {
			continue // nothing new is needed for it
		}
		sort.Slice(group, func(i, j int) bool { return order[group[i]] < order[group[j]] })
		for _, b := range group {
			out[b] = group
		}
	}
	return out
}

// bindRefs lists the sibling `channel` bindings one of them calls. A parameter
// of the same name is what the body means, so it stops the edge.
func bindRefs(b *Bind, byName map[string]*Bind) []*Bind {
	bound := map[string]bool{}
	for _, p := range b.Params {
		BindPatternVars(p, bound)
	}
	free := map[string]bool{}
	FreeVars(b.Value, bound, free)

	names := make([]string, 0, len(free))
	for name := range free {
		names = append(names, name)
	}
	sort.Strings(names) // so the walk below is the same on every run

	var out []*Bind
	for _, name := range names {
		if dep, isSibling := byName[name]; isSibling && dep != b {
			out = append(out, dep)
		}
	}
	return out
}
