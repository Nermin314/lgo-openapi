package source

import "strings"

// Kind says what a handler symbol names.
type Kind int

const (
	// Unknown is a handler the generator can't locate, such as "health check".
	Unknown Kind = iota
	// Func is a package-level function: "app/handlers/posts.Index".
	Func
	// Method is a method: "app/handlers/posts.(*Controller).Index".
	Method
	// Closure is a function literal: "app/routes.Web.func1".
	Closure
)

// Symbol is a parsed route:list handler name.
type Symbol struct {
	Raw     string
	Package string // import path, such as "app/handlers/posts"
	Name    string // function or method name; for a closure, the enclosing function
	Recv    string // receiver type name for methods, without "*"
	Kind    Kind
}

// ParseSymbol splits a handler name as runtime.FuncForPC prints it. A
// package path whose last element has dots, such as the root package of
// module "go.laravel.com", is ambiguous on its own: ParseSymbol assumes the
// package ends at the first dot after the last slash. Use [ParseSymbolWith]
// when the set of packages is known.
func ParseSymbol(raw string) Symbol {
	return ParseSymbolWith(raw, nil)
}

// ParseSymbolWith is [ParseSymbol], but it picks the longest prefix of raw
// that known reports as a package, before falling back to the first dot.
func ParseSymbolWith(raw string, known func(pkgPath string) bool) Symbol {
	if strings.ContainsAny(raw, " ") || raw == "" {
		return Symbol{Raw: raw}
	}
	slash := strings.LastIndex(raw, "/")
	end := -1
	if known != nil {
		for i := len(raw) - 1; i > slash; i-- {
			if raw[i] == '.' && known(raw[:i]) {
				end = i
				break
			}
		}
	}
	if end < 0 {
		dot := strings.Index(raw[slash+1:], ".")
		if dot < 0 {
			return Symbol{Raw: raw}
		}
		end = slash + 1 + dot
	}

	return split(raw, end)
}

// split parses raw with its package path ending at index end.
func split(raw string, end int) Symbol {
	s := Symbol{Raw: raw, Package: raw[:end]}
	rest := raw[end+1:]

	if strings.HasPrefix(rest, "(") { // (*T).M or (T).M
		close := strings.Index(rest, ")")
		if close < 0 || close+2 > len(rest) {
			return Symbol{Raw: raw}
		}
		s.Recv = strings.TrimPrefix(rest[1:close], "*")
		rest = rest[close+2:]
		s.Kind = Method
	} else {
		s.Kind = Func
	}

	parts := strings.Split(rest, ".")
	s.Name = strings.TrimSuffix(parts[0], "-fm") // method values print as "M-fm"
	if len(parts) > 1 {
		s.Kind = Closure
	}

	return s
}
