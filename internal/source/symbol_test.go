package source

import "testing"

func TestParseSymbol(t *testing.T) {
	tests := []struct {
		raw  string
		want Symbol
	}{
		{"app/handlers/api/posts.Index", Symbol{Package: "app/handlers/api/posts", Name: "Index", Kind: Func}},
		{"app/routes.version", Symbol{Package: "app/routes", Name: "version", Kind: Func}},
		{"app/routes.Web.func1", Symbol{Package: "app/routes", Name: "Web", Kind: Closure}},
		{"go.laravel.com/routing.(*Channels).Authorize", Symbol{Package: "go.laravel.com/routing", Name: "Authorize", Recv: "Channels", Kind: Method}},
		{"app/handlers.(Posts).Show-fm", Symbol{Package: "app/handlers", Name: "Show", Recv: "Posts", Kind: Method}},
		// Ambiguous without knowing the packages: the first-dot rule applies.
		{"go.laravel.com.notFound", Symbol{Package: "go", Name: "laravel", Kind: Closure}},
		{"health check", Symbol{}},
		{"", Symbol{}},
	}
	for _, tt := range tests {
		got := ParseSymbol(tt.raw)
		tt.want.Raw = tt.raw
		if got != tt.want {
			t.Errorf("ParseSymbol(%q) = %+v, want %+v", tt.raw, got, tt.want)
		}
	}
}

func TestParseSymbolWithKnownPackages(t *testing.T) {
	known := func(p string) bool { return p == "go.laravel.com" || p == "example.com/app/handlers" }
	tests := []struct {
		raw  string
		want Symbol
	}{
		{"go.laravel.com.notFound", Symbol{Package: "go.laravel.com", Name: "notFound", Kind: Func}},
		{"go.laravel.com.mountedDisk.serve", Symbol{Package: "go.laravel.com", Name: "mountedDisk", Kind: Closure}},
		{"example.com/app/handlers.(*Posts).Show", Symbol{Package: "example.com/app/handlers", Name: "Show", Recv: "Posts", Kind: Method}},
		{"example.com/app/other.Run", Symbol{Package: "example.com/app/other", Name: "Run", Kind: Func}},
	}
	for _, tt := range tests {
		got := ParseSymbolWith(tt.raw, known)
		tt.want.Raw = tt.raw
		if got != tt.want {
			t.Errorf("ParseSymbolWith(%q) = %+v, want %+v", tt.raw, got, tt.want)
		}
	}
}
