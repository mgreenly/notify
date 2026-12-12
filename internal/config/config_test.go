package config_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/mgreenly/notify/internal/config"
	"github.com/mgreenly/notify/internal/diag"
)

const (
	defaultExchange = "https://oauth2.googleapis.com/token"
	defaultConsent  = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultGmail    = "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"
)

// write puts contents in a fresh config file and returns its path.
func write(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

// summary returns the Summary of err, which must be a *diag.Error.
func summary(t *testing.T, err error) string {
	t.Helper()
	var de *diag.Error
	if !errors.As(err, &de) {
		t.Fatalf("error %v (%T) is not a *diag.Error", err, err)
	}
	return de.Summary
}

// loadProblem loads contents and returns the problem Load reports.
func loadProblem(t *testing.T, contents string) string {
	t.Helper()
	path := write(t, contents)
	_, err := config.Load(path)
	if err == nil {
		t.Fatalf("Load(%q) succeeded", contents)
	}
	s := summary(t, err)
	prefix := "config " + path + ": "
	if !strings.HasPrefix(s, prefix) {
		t.Fatalf("summary %q lacks prefix %q", s, prefix)
	}
	return strings.TrimPrefix(s, prefix)
}

func mustLoad(t *testing.T, contents string) config.Config {
	t.Helper()
	path := write(t, contents)
	c, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load(%q): %v", contents, err)
	}
	return c
}

// The endpoints fullFile names.
const (
	exchangeURL = "http://127.0.0.1:1/token"
	consentURL  = "http://127.0.0.1:2/auth"
	sendURL     = "https://127.0.0.1:3/send"
)

const fullFile = `{
	"from": "agent@example.com",
	"from_name": "Agent",
	"to": "me@example.com",
	"client_id_command": ["id-cmd", "a"],
	"client_secret_command": ["secret-cmd", "b"],
	"refresh_token_command": ["refresh-cmd", "c"],
	"store_refresh_token_command": ["store-cmd", "d"],
	"token_endpoint": "http://127.0.0.1:1/token",
	"consent_endpoint": "http://127.0.0.1:2/auth",
	"gmail_endpoint": "https://127.0.0.1:3/send"
}`

// R-SBOF-LKWT
func TestConfigFields(t *testing.T) {
	path := write(t, fullFile)
	got, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{
		Path:                     path,
		From:                     "agent@example.com",
		FromName:                 "Agent",
		To:                       "me@example.com",
		ClientIDCommand:          []string{"id-cmd", "a"},
		ClientSecretCommand:      []string{"secret-cmd", "b"},
		RefreshTokenCommand:      []string{"refresh-cmd", "c"},
		StoreRefreshTokenCommand: []string{"store-cmd", "d"},
		TokenEndpoint:            exchangeURL,
		ConsentEndpoint:          consentURL,
		GmailEndpoint:            sendURL,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// R-SCWB-ZCNI
func TestMaxBytes(t *testing.T) {
	if config.MaxBytes != 1048576 {
		t.Fatalf("MaxBytes = %d", config.MaxBytes)
	}
}

// R-SE48-D4E7
func TestAPI(t *testing.T) {
	api := struct {
		path  func(func(string) string) (string, error)
		load  func(string) (config.Config, error)
		send  func(config.Config) error
		login func(config.Config) error
	}{config.Path, config.Load, config.Config.RequireSend, config.Config.RequireLogin}
	p, err := api.path(env(map[string]string{"XDG_CONFIG_HOME": t.TempDir()}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := api.load(p); err == nil {
		t.Fatal("Load of a missing file succeeded")
	}
	c := mustLoad(t, fullFile)
	if err := api.send(c); err != nil {
		t.Fatal(err)
	}
	if err := api.login(c); err != nil {
		t.Fatal(err)
	}
}

// R-SFC4-QW4W
func TestPathXDG(t *testing.T) {
	for _, home := range []string{"", "/home/someone"} {
		got, err := config.Path(env(map[string]string{"XDG_CONFIG_HOME": "/x/cfg", "HOME": home}))
		if err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join("/x/cfg", "notify/config.json"); got != want {
			t.Fatalf("HOME=%q: got %q, want %q", home, got, want)
		}
	}
}

// R-SGK1-4NVL
func TestPathHome(t *testing.T) {
	got, err := config.Path(env(map[string]string{"XDG_CONFIG_HOME": "", "HOME": "/home/someone"}))
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join("/home/someone", ".config/notify/config.json"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// R-SHRX-IFMA
func TestPathNoHome(t *testing.T) {
	_, err := config.Path(env(map[string]string{}))
	var de *diag.Error
	if !errors.As(err, &de) {
		t.Fatalf("error %v (%T) is not a *diag.Error", err, err)
	}
	if de.Summary != "cannot find the config: HOME is not set" || de.Detail != "" {
		t.Fatalf("got %+v", de)
	}
}

// R-SIZT-W7CZ
func TestErrorShape(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		path string
		run  func(path string) error
	}{
		{"missing", filepath.Join(dir, "nope.json"), func(p string) error { _, err := config.Load(p); return err }},
		{"directory", dir, func(p string) error { _, err := config.Load(p); return err }},
		{"bad json", write(t, "{"), func(p string) error { _, err := config.Load(p); return err }},
		{"bad value", write(t, `{"to": "x"}`), func(p string) error { _, err := config.Load(p); return err }},
		{"send", write(t, `{}`), func(p string) error {
			c, err := config.Load(p)
			if err != nil {
				return err
			}
			return c.RequireSend()
		}},
		{"login", write(t, `{}`), func(p string) error {
			c, err := config.Load(p)
			if err != nil {
				return err
			}
			return c.RequireLogin()
		}},
	}
	for _, tc := range cases {
		err := tc.run(tc.path)
		var de *diag.Error
		if !errors.As(err, &de) {
			t.Fatalf("%s: error %v (%T) is not a *diag.Error", tc.name, err, err)
		}
		if de.Detail != "" {
			t.Fatalf("%s: Detail = %q", tc.name, de.Detail)
		}
		prefix := "config " + tc.path + ": "
		if !strings.HasPrefix(de.Summary, prefix) || len(de.Summary) == len(prefix) {
			t.Fatalf("%s: summary %q is not %q followed by a problem", tc.name, de.Summary, prefix)
		}
	}
}

// R-SK7Q-9Z3O
func TestLoadMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	_, err := config.Load(path)
	if got, want := summary(t, err), "config "+path+": file does not exist"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// R-SLFM-NQUD
func TestLoadUnreadable(t *testing.T) {
	path := t.TempDir()
	_, err := config.Load(path)
	if got, want := summary(t, err), "config "+path+": cannot read: "+syscall.EISDIR.Error(); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// R-SMNJ-1IL2
func TestLoadTooLarge(t *testing.T) {
	want := "larger than 1048576 bytes"
	if got := loadProblem(t, "{}"+strings.Repeat(" ", config.MaxBytes-1)); got != want {
		t.Fatalf("MaxBytes+1 bytes: got %q, want %q", got, want)
	}
	if _, err := config.Load(write(t, "{}"+strings.Repeat(" ", config.MaxBytes-2))); err != nil {
		t.Fatalf("MaxBytes bytes: %v", err)
	}

	// A FIFO holds exactly MaxBytes+1 bytes while its writer stays open: a
	// Load that asked for one byte more would block, so returning proves it
	// read no more than MaxBytes+1.
	path := filepath.Join(t.TempDir(), "config.json")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	wrote := make(chan error, 1)
	go func() {
		w, err := os.OpenFile(filepath.Clean(path), os.O_WRONLY, 0)
		if err != nil {
			wrote <- err
			return
		}
		_, err = w.Write(bytes.Repeat([]byte(" "), config.MaxBytes+1))
		wrote <- err
		<-done
		_ = w.Close()
	}()
	_, err := config.Load(path)
	close(done)
	if werr := <-wrote; werr != nil {
		t.Fatal(werr)
	}
	if got := summary(t, err); got != "config "+path+": "+want {
		t.Fatalf("FIFO: got %q", got)
	}
}

// R-SNVF-FABR
func TestLoadInvalidJSON(t *testing.T) {
	for _, contents := range []string{"", "{", `{"from": }`, "{} {}", "nope"} {
		if got := loadProblem(t, contents); got != "not valid JSON" {
			t.Fatalf("%q: got %q", contents, got)
		}
	}
}

// R-SQB8-6TT5
func TestLoadNotObject(t *testing.T) {
	for _, contents := range []string{"[]", `"s"`, "1", "null", "true"} {
		if got := loadProblem(t, contents); got != "not a JSON object" {
			t.Fatalf("%q: got %q", contents, got)
		}
	}
}

// R-SRJ4-KLJU
func TestLoadUnknownKey(t *testing.T) {
	cases := map[string]string{
		`{"zeta": 1, "alpha": 2}`:                      `unknown key "zeta"`,
		`{"from": "a@example.com", "From": "x"}`:       `unknown key "From"`,
		`{"to": "a@example.com", "extra": {}, "z": 1}`: `unknown key "extra"`,
	}
	for contents, want := range cases {
		if got := loadProblem(t, contents); got != want {
			t.Fatalf("%q: got %q, want %q", contents, got, want)
		}
	}
}

// R-SSR0-YDAJ
func TestLoadDuplicateKeyKeepsLast(t *testing.T) {
	c := mustLoad(t, `{"from": 5, "from": "a@example.com", "to": "b@example.com", "to": "c@example.com"}`)
	if c.From != "a@example.com" || c.To != "c@example.com" {
		t.Fatalf("got From %q To %q", c.From, c.To)
	}
	if got := loadProblem(t, `{"to": "c@example.com", "to": 5}`); got != `"to" must be a string` {
		t.Fatalf("got %q", got)
	}
}

// R-STYX-C518
func TestLoadMustBeString(t *testing.T) {
	keys := []string{"from", "to", "from_name", "token_endpoint", "consent_endpoint", "gmail_endpoint"}
	for _, key := range keys {
		for _, v := range []string{"null", "1", "true", "[]", "{}", `["a@example.com"]`} {
			contents := `{"` + key + `": ` + v + `}`
			if got, want := loadProblem(t, contents), strconv.Quote(key)+" must be a string"; got != want {
				t.Fatalf("%s: got %q, want %q", contents, got, want)
			}
		}
	}
}

// R-SV6T-PWRX
func TestLoadMustBeCommand(t *testing.T) {
	keys := []string{"client_id_command", "client_secret_command", "refresh_token_command", "store_refresh_token_command"}
	for _, key := range keys {
		for _, v := range []string{"null", `"cmd"`, "[]", `[""]`, `["", "x"]`, `["cmd", 1]`, `[null]`, "{}"} {
			contents := `{"` + key + `": ` + v + `}`
			if got, want := loadProblem(t, contents), strconv.Quote(key)+" must be a non-empty array of strings"; got != want {
				t.Fatalf("%s: got %q, want %q", contents, got, want)
			}
		}
	}
}

// R-W0WT-EDHS
func TestLoadNotAddress(t *testing.T) {
	// address returns a bare address n bytes long.
	address := func(n int) string { return "a@" + strings.Repeat("b", n-6) + ".com" }
	bad := []string{
		// net/mail accepts these, but they are not ASCII.
		"é@example.com",
		"a@exämple.com",
		"日本@例え.jp",
		"",
		"nope",
		"Agent <a@example.com>",
		"<a@example.com>",
		"a@example.com, b@example.com",
		"a@example.com\r\nBcc: x@example.com",
		" a@example.com",
		address(255),
	}
	for _, key := range []string{"from", "to"} {
		for _, v := range bad {
			contents := `{"` + key + `": ` + strconv.Quote(v) + `}`
			if got, want := loadProblem(t, contents), strconv.Quote(key)+" is not an email address"; got != want {
				t.Fatalf("%s: got %q, want %q", contents, got, want)
			}
		}
		for _, v := range []string{"a@example.com", address(254)} {
			mustLoad(t, `{"`+key+`": `+strconv.Quote(v)+`}`)
		}
	}
}

// R-SXMM-HG9B
func TestLoadFromNameLineBreak(t *testing.T) {
	for _, v := range []string{"a\rb", "a\nb", "\r\n", "x\n"} {
		contents := `{"from_name": ` + strconv.Quote(v) + `}`
		if got := loadProblem(t, contents); got != `"from_name" contains a line break` {
			t.Fatalf("%s: got %q", contents, got)
		}
	}
	if c := mustLoad(t, `{"from_name": "A \"quoted\" name\t"}`); c.FromName != "A \"quoted\" name\t" {
		t.Fatalf("got %q", c.FromName)
	}
}

// R-SYUI-V800
func TestLoadNotURL(t *testing.T) {
	bad := []string{"", "example.com/token", "/token", "ftp://example.com/x", "file:///etc/passwd", "http://", "https:///path", "http:opaque", "::", "http://:80", "https://:443/x", "http://:0"}
	for _, key := range []string{"token_endpoint", "consent_endpoint", "gmail_endpoint"} {
		for _, v := range bad {
			contents := `{"` + key + `": ` + strconv.Quote(v) + `}`
			if got, want := loadProblem(t, contents), strconv.Quote(key)+" is not an http or https URL"; got != want {
				t.Fatalf("%s: got %q, want %q", contents, got, want)
			}
		}
		for _, v := range []string{"http://127.0.0.1:8080/x", "https://example.com"} {
			mustLoad(t, `{"`+key+`": `+strconv.Quote(v)+`}`)
		}
	}
}

// R-T02F-8ZQP
func TestLoadProblemOrder(t *testing.T) {
	cases := []struct{ contents, want string }{
		{`[{"bogus": 1}`, "not valid JSON"},
		{`[{"bogus": 1}]`, "not a JSON object"},
		{`{"from": 1, "bogus": 2}`, `unknown key "bogus"`},
	}
	// Every value bad; each step fixes the key reported before.
	values := []struct{ key, bad, good, want string }{
		{"from", "1", `"a@example.com"`, `"from" must be a string`},
		{"from_name", `"a\nb"`, `"A"`, `"from_name" contains a line break`},
		{"to", `"nope"`, `"b@example.com"`, `"to" is not an email address`},
		{"client_id_command", "[]", `["a"]`, `"client_id_command" must be a non-empty array of strings`},
		{"client_secret_command", "[]", `["b"]`, `"client_secret_command" must be a non-empty array of strings`},
		{"refresh_token_command", "[]", `["c"]`, `"refresh_token_command" must be a non-empty array of strings`},
		{"store_refresh_token_command", "[]", `["d"]`, `"store_refresh_token_command" must be a non-empty array of strings`},
		{"token_endpoint", `"x"`, `"http://h/t"`, `"token_endpoint" is not an http or https URL`},
		{"consent_endpoint", `"x"`, `"http://h/c"`, `"consent_endpoint" is not an http or https URL`},
		{"gmail_endpoint", `"x"`, `"http://h/g"`, `"gmail_endpoint" is not an http or https URL`},
	}
	for fixed, step := range values {
		// Keys written in reverse order, so file order is not check order.
		var parts []string
		for i := len(values) - 1; i >= 0; i-- {
			v := values[i].bad
			if i < fixed {
				v = values[i].good
			}
			parts = append(parts, strconv.Quote(values[i].key)+": "+v)
		}
		cases = append(cases, struct{ contents, want string }{"{" + strings.Join(parts, ", ") + "}", step.want})
	}
	for _, tc := range cases {
		if got := loadProblem(t, tc.contents); got != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.contents, got, tc.want)
		}
	}
}

// R-T1AB-MRHE
func TestLoadValues(t *testing.T) {
	path := write(t, `{}`)
	got, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := config.Config{Path: path, TokenEndpoint: defaultExchange, ConsentEndpoint: defaultConsent, GmailEndpoint: defaultGmail}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("empty: got %+v, want %+v", got, want)
	}
	if got.ClientIDCommand != nil || got.ClientSecretCommand != nil || got.RefreshTokenCommand != nil || got.StoreRefreshTokenCommand != nil {
		t.Fatalf("absent commands not nil: %+v", got)
	}

	const upperURL = "HTTP://Example.com:9/a?b=c#d"
	path = write(t, `{"from_name": "Ägent é ", "client_id_command": ["sh", "-c", "", " x "], "token_endpoint": "HTTP://Example.com:9/a?b=c#d"}`)
	got, err = config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want = config.Config{
		Path:            path,
		FromName:        "Ägent é ",
		ClientIDCommand: []string{"sh", "-c", "", " x "},
		TokenEndpoint:   upperURL,
		ConsentEndpoint: defaultConsent,
		GmailEndpoint:   defaultGmail,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("partial: got %+v, want %+v", got, want)
	}
}

func requireProblem(t *testing.T, path string, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	return strings.TrimPrefix(summary(t, err), "config "+path+": ")
}

// R-T2I8-0J83
func TestRequireSend(t *testing.T) {
	full := config.Config{
		Path:                "/p/config.json",
		From:                "a@example.com",
		To:                  "b@example.com",
		ClientIDCommand:     []string{"a"},
		ClientSecretCommand: []string{"b"},
		RefreshTokenCommand: []string{"c"},
	}
	if err := full.RequireSend(); err != nil {
		t.Fatalf("sufficient config: %v", err)
	}
	c := full
	c.From, c.To, c.ClientIDCommand, c.ClientSecretCommand, c.RefreshTokenCommand = "", "", nil, nil, nil
	steps := []struct {
		want string
		fix  func(*config.Config)
	}{
		{`missing "from"`, func(c *config.Config) { c.From = full.From }},
		{`missing "to"`, func(c *config.Config) { c.To = full.To }},
		{`missing "client_id_command"`, func(c *config.Config) { c.ClientIDCommand = full.ClientIDCommand }},
		{`missing "client_secret_command"`, func(c *config.Config) { c.ClientSecretCommand = full.ClientSecretCommand }},
		{`missing "refresh_token_command"`, func(c *config.Config) { c.RefreshTokenCommand = full.RefreshTokenCommand }},
	}
	for _, s := range steps {
		if got := requireProblem(t, c.Path, c.RequireSend()); got != s.want {
			t.Fatalf("got %q, want %q", got, s.want)
		}
		s.fix(&c)
	}
	if err := c.RequireSend(); err != nil {
		t.Fatal(err)
	}
}

// R-T3Q4-EAYS
func TestRequireLogin(t *testing.T) {
	full := config.Config{
		Path:                     "/p/config.json",
		ClientIDCommand:          []string{"a"},
		ClientSecretCommand:      []string{"b"},
		StoreRefreshTokenCommand: []string{"d"},
	}
	if err := full.RequireLogin(); err != nil {
		t.Fatalf("sufficient config: %v", err)
	}
	c := full
	c.ClientIDCommand, c.ClientSecretCommand, c.StoreRefreshTokenCommand = nil, nil, nil
	steps := []struct {
		want string
		fix  func(*config.Config)
	}{
		{`missing "client_id_command"`, func(c *config.Config) { c.ClientIDCommand = full.ClientIDCommand }},
		{`missing "client_secret_command"`, func(c *config.Config) { c.ClientSecretCommand = full.ClientSecretCommand }},
		{`missing "store_refresh_token_command"`, func(c *config.Config) { c.StoreRefreshTokenCommand = full.StoreRefreshTokenCommand }},
	}
	for _, s := range steps {
		if got := requireProblem(t, c.Path, c.RequireLogin()); got != s.want {
			t.Fatalf("got %q, want %q", got, s.want)
		}
		s.fix(&c)
	}
	if err := c.RequireLogin(); err != nil {
		t.Fatal(err)
	}
}
