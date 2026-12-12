// Package config finds, reads and checks notify's settings file, one JSON
// object, and hands back a Config. Load rejects anything wrong with what is
// present; RequireSend and RequireLogin then reject a key their command needs
// and is absent.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/mgreenly/notify/internal/diag"
)

// MaxBytes is the largest config file Load accepts.
const MaxBytes = 1048576

// The JSON keys of the config file.
const (
	keyFrom                     = "from"
	keyFromName                 = "from_name"
	keyTo                       = "to"
	keyClientIDCommand          = "client_id_command"
	keyClientSecretCommand      = "client_secret_command"
	keyRefreshTokenCommand      = "refresh_token_command"
	keyStoreRefreshTokenCommand = "store_refresh_token_command"
	keyTokenEndpoint            = "token_endpoint"
	keyConsentEndpoint          = "consent_endpoint"
	keyGmailEndpoint            = "gmail_endpoint"
)

// The endpoints used when the file names none.
const (
	defaultExchangeURL = "https://oauth2.googleapis.com/token"
	defaultConsentURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultSendURL     = "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"
)

// maxAddressBytes is the longest address accepted for from or to.
const maxAddressBytes = 254

// Config holds the file's path and the values of its keys.
type Config struct {
	Path                     string
	From                     string
	FromName                 string
	To                       string
	ClientIDCommand          []string
	ClientSecretCommand      []string
	RefreshTokenCommand      []string
	StoreRefreshTokenCommand []string
	TokenEndpoint            string
	ConsentEndpoint          string
	GmailEndpoint            string
}

// Path returns where the config file lives: under XDG_CONFIG_HOME when it is
// set and not empty, otherwise under HOME.
func Path(getenv func(string) string) (string, error) {
	if xdg := getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "notify", "config.json"), nil
	}
	if home := getenv("HOME"); home != "" {
		return filepath.Join(home, ".config", "notify", "config.json"), nil
	}
	return "", &diag.Error{Summary: "cannot find the config: HOME is not set"}
}

// Load reads the file at path, reading at most MaxBytes+1 bytes of it, and
// checks every key present.
func Load(path string) (Config, error) {
	data, err := read(path)
	if err != nil {
		return Config{}, err
	}
	values, err := parse(path, data)
	if err != nil {
		return Config{}, err
	}
	c := Config{
		Path:            path,
		TokenEndpoint:   defaultExchangeURL,
		ConsentEndpoint: defaultConsentURL,
		GmailEndpoint:   defaultSendURL,
	}
	fields := []struct {
		key  string
		str  *string
		cmd  *[]string
		kind kind
	}{
		{key: keyFrom, str: &c.From, kind: kindAddress},
		{key: keyFromName, str: &c.FromName, kind: kindName},
		{key: keyTo, str: &c.To, kind: kindAddress},
		{key: keyClientIDCommand, cmd: &c.ClientIDCommand},
		{key: keyClientSecretCommand, cmd: &c.ClientSecretCommand},
		{key: keyRefreshTokenCommand, cmd: &c.RefreshTokenCommand},
		{key: keyStoreRefreshTokenCommand, cmd: &c.StoreRefreshTokenCommand},
		{key: keyTokenEndpoint, str: &c.TokenEndpoint, kind: kindURL},
		{key: keyConsentEndpoint, str: &c.ConsentEndpoint, kind: kindURL},
		{key: keyGmailEndpoint, str: &c.GmailEndpoint, kind: kindURL},
	}
	for _, f := range fields {
		raw, ok := values[f.key]
		if !ok {
			continue
		}
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return Config{}, failure(path, "not valid JSON")
		}
		if f.cmd != nil {
			argv, ok := command(v)
			if !ok {
				return Config{}, failure(path, strconv.Quote(f.key)+" must be a non-empty array of strings")
			}
			*f.cmd = argv
			continue
		}
		s, ok := v.(string)
		if !ok {
			return Config{}, failure(path, strconv.Quote(f.key)+" must be a string")
		}
		if problem := f.kind.check(f.key, s); problem != "" {
			return Config{}, failure(path, problem)
		}
		*f.str = s
	}
	return c, nil
}

// RequireSend reports the first key send needs that the config lacks.
func (c Config) RequireSend() error {
	return c.require([]required{
		{keyFrom, c.From != ""},
		{keyTo, c.To != ""},
		{keyClientIDCommand, c.ClientIDCommand != nil},
		{keyClientSecretCommand, c.ClientSecretCommand != nil},
		{keyRefreshTokenCommand, c.RefreshTokenCommand != nil},
	})
}

// RequireLogin reports the first key login needs that the config lacks.
func (c Config) RequireLogin() error {
	return c.require([]required{
		{keyClientIDCommand, c.ClientIDCommand != nil},
		{keyClientSecretCommand, c.ClientSecretCommand != nil},
		{keyStoreRefreshTokenCommand, c.StoreRefreshTokenCommand != nil},
	})
}

type required struct {
	key string
	set bool
}

func (c Config) require(keys []required) error {
	for _, k := range keys {
		if !k.set {
			return failure(c.Path, "missing "+strconv.Quote(k.key))
		}
	}
	return nil
}

func failure(path, problem string) *diag.Error {
	return &diag.Error{Summary: "config " + path + ": " + problem}
}

// read returns the file's contents, failing when it holds more than MaxBytes.
func read(path string) ([]byte, error) {
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, failure(path, "file does not exist")
		}
		return nil, failure(path, "cannot read: "+reason(err))
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return nil, failure(path, "cannot read: "+reason(err))
	}
	if len(data) > MaxBytes {
		return nil, failure(path, "larger than "+strconv.Itoa(MaxBytes)+" bytes")
	}
	return data, nil
}

// reason is the operating system's reason for err, without the path.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// parse checks that data is a JSON object of known keys and returns each
// key's last value.
func parse(path string, data []byte) (map[string]json.RawMessage, error) {
	if !json.Valid(data) {
		return nil, failure(path, "not valid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, failure(path, "not valid JSON")
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, failure(path, "not a JSON object")
	}
	values := map[string]json.RawMessage{}
	unknown, haveUnknown := "", false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, failure(path, "not valid JSON")
		}
		key, _ := tok.(string)
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, failure(path, "not valid JSON")
		}
		if !known(key) {
			if !haveUnknown {
				unknown, haveUnknown = key, true
			}
			continue
		}
		values[key] = raw
	}
	if haveUnknown {
		return nil, failure(path, "unknown key "+strconv.Quote(unknown))
	}
	return values, nil
}

func known(key string) bool {
	switch key {
	case keyFrom, keyFromName, keyTo,
		keyClientIDCommand, keyClientSecretCommand, keyRefreshTokenCommand, keyStoreRefreshTokenCommand,
		keyTokenEndpoint, keyConsentEndpoint, keyGmailEndpoint:
		return true
	}
	return false
}

// command returns v as an argv when it is a non-empty array of strings whose
// first string is not empty.
func command(v any) ([]string, bool) {
	items, ok := v.([]any)
	if !ok || len(items) == 0 {
		return nil, false
	}
	argv := make([]string, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, false
		}
		argv[i] = s
	}
	if argv[0] == "" {
		return nil, false
	}
	return argv, true
}

// kind is the check a string value gets beyond being a string.
type kind int

const (
	kindAddress kind = iota
	kindName
	kindURL
)

func (k kind) check(key, s string) string {
	switch k {
	case kindAddress:
		if !bareAddress(s) {
			return strconv.Quote(key) + " is not an email address"
		}
	case kindName:
		if strings.ContainsAny(s, "\r\n") {
			return strconv.Quote(key) + " contains a line break"
		}
	case kindURL:
		if !webURL(s) {
			return strconv.Quote(key) + " is not an http or https URL"
		}
	}
	return ""
}

func bareAddress(s string) bool {
	if len(s) > maxAddressBytes {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	a, err := mail.ParseAddress(s)
	return err == nil && a.Name == "" && a.Address == s
}

func webURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil || !u.IsAbs() {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}
