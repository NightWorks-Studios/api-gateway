package gateway

import (
	"strings"

	"api-gateway/internal/model"
)

type CompiledRoute struct {
	Route    model.Route
	Bindings []CompiledBinding
	Methods  map[string]struct{}
}

type CompiledBinding struct {
	Binding  model.RouteBinding
	Upstream model.Upstream
}

type MatchResult struct {
	Compiled *CompiledRoute
	Params   map[string]string
	Wildcard string
}

type trieNode struct {
	staticChildren map[string]*trieNode
	paramChild     *trieNode
	paramName      string
	wildChild      *trieNode
	wildName       string
	routes         []*CompiledRoute
}

func newTrieNode() *trieNode {
	return &trieNode{staticChildren: make(map[string]*trieNode)}
}

// PathMatcher is an immutable trie-based router supporting static, :param, and *wildcard paths.
type PathMatcher struct {
	root *trieNode
}

func NewPathMatcher() *PathMatcher {
	return &PathMatcher{root: newTrieNode()}
}

func (m *PathMatcher) Add(cr *CompiledRoute) {
	segs := splitPath(cr.Route.Path)
	cur := m.root
	for _, seg := range segs {
		if strings.HasPrefix(seg, "*") {
			if cur.wildChild == nil {
				cur.wildChild = newTrieNode()
				cur.wildName = strings.TrimPrefix(seg, "*")
			}
			cur = cur.wildChild
			break
		}
		if strings.HasPrefix(seg, ":") {
			if cur.paramChild == nil {
				cur.paramChild = newTrieNode()
				cur.paramName = strings.TrimPrefix(seg, ":")
			}
			cur = cur.paramChild
			continue
		}
		next, ok := cur.staticChildren[seg]
		if !ok {
			next = newTrieNode()
			cur.staticChildren[seg] = next
		}
		cur = next
	}
	cur.routes = append(cur.routes, cr)
}

func (m *PathMatcher) Match(method, reqPath string) (*MatchResult, bool) {
	segs := splitPath(reqPath)
	params := make(map[string]string)
	return m.matchNode(m.root, segs, 0, strings.ToUpper(method), params)
}

func (m *PathMatcher) matchNode(node *trieNode, segs []string, idx int, method string, params map[string]string) (*MatchResult, bool) {
	if idx == len(segs) {
		if cr := pickMethodRoute(node.routes, method); cr != nil {
			return &MatchResult{Compiled: cr, Params: cloneMap(params)}, true
		}
		if node.wildChild != nil {
			if cr := pickMethodRoute(node.wildChild.routes, method); cr != nil {
				return &MatchResult{Compiled: cr, Params: cloneMap(params), Wildcard: ""}, true
			}
		}
		return nil, false
	}

	seg := segs[idx]
	if child, ok := node.staticChildren[seg]; ok {
		if res, matched := m.matchNode(child, segs, idx+1, method, params); matched {
			return res, true
		}
	}
	if node.paramChild != nil {
		params[node.paramName] = seg
		if res, matched := m.matchNode(node.paramChild, segs, idx+1, method, params); matched {
			return res, true
		}
		delete(params, node.paramName)
	}
	if node.wildChild != nil {
		if cr := pickMethodRoute(node.wildChild.routes, method); cr != nil {
			rest := strings.Join(segs[idx:], "/")
			cp := cloneMap(params)
			if node.wildName != "" {
				cp[node.wildName] = rest
			}
			return &MatchResult{Compiled: cr, Params: cp, Wildcard: rest}, true
		}
	}
	return nil, false
}

func pickMethodRoute(routes []*CompiledRoute, method string) *CompiledRoute {
	for _, r := range routes {
		if len(r.Methods) == 0 {
			return r
		}
		if _, ok := r.Methods[method]; ok {
			return r
		}
	}
	return nil
}

func splitPath(p string) []string {
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "/")
}

func cloneMap(src map[string]string) map[string]string {
	if len(src) == 0 {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}
