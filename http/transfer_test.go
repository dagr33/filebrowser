package fbhttp

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/asdine/storm/v3"

	"github.com/filebrowser/filebrowser/v2/rules"
	"github.com/filebrowser/filebrowser/v2/settings"
	"github.com/filebrowser/filebrowser/v2/storage"
	"github.com/filebrowser/filebrowser/v2/storage/bolt"
	"github.com/filebrowser/filebrowser/v2/transfer"
	"github.com/filebrowser/filebrowser/v2/users"
)

type transferEnv struct {
	t    *testing.T
	root string
	st   *storage.Storage
	key  []byte
}

var senderPerm = users.Permissions{Create: true, Share: true, Download: true}

func newTransferEnv(t *testing.T) *transferEnv {
	t.Helper()

	db, err := storm.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	st, err := bolt.NewStorage(db)
	if err != nil {
		t.Fatal(err)
	}

	env := &transferEnv{t: t, root: t.TempDir(), st: st, key: []byte("test-signing-key")}
	if err := st.Settings.Save(&settings.Settings{Key: env.key, FileMode: 0o640, DirMode: 0o750}); err != nil {
		t.Fatal(err)
	}
	return env
}

func (e *transferEnv) user(name string, perm users.Permissions, deny ...string) *users.User {
	e.t.Helper()

	u := &users.User{Username: name, Password: "pw", Scope: "/" + name, Perm: perm}
	for _, path := range deny {
		u.Rules = append(u.Rules, rules.Rule{Path: path})
	}
	if err := os.MkdirAll(filepath.Join(e.root, name), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := e.st.Users.Save(u); err != nil {
		e.t.Fatal(err)
	}
	return u
}

func (e *transferEnv) write(path, content string) {
	e.t.Helper()

	path = filepath.Join(e.root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *transferEnv) expect(path, content string) {
	e.t.Helper()

	got, err := os.ReadFile(filepath.Join(e.root, path))
	if err != nil {
		e.t.Fatal(err)
	}
	if string(got) != content {
		e.t.Fatalf("%s: expected %q, got %q", path, content, got)
	}
}

// expectNothing checks that a failed transfer left no trace.
func (e *transferEnv) expectNothing(to *users.User) {
	e.t.Helper()

	entries, err := os.ReadDir(filepath.Join(e.root, to.Username, "Received"))
	if err != nil && !os.IsNotExist(err) {
		e.t.Fatal(err)
	}
	if len(entries) != 0 {
		e.t.Fatalf("expected no delivered files, got %v", entries)
	}
	if inbox := e.inbox(to); len(inbox) != 0 {
		e.t.Fatalf("expected an empty inbox, got %+v", inbox)
	}
}

func (e *transferEnv) do(fn handleFunc, as *users.User, method, contentType, body string) *httptest.ResponseRecorder {
	e.t.Helper()

	req := httptest.NewRequest(method, "/", strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Auth", signShareTestToken(e.t, as.ID, as.Username, as.Perm, e.key))
	rec := httptest.NewRecorder()
	handle(fn, "", e.st, &settings.Server{Root: e.root}).ServeHTTP(rec, req)
	return rec
}

// send posts a form made of the given name and value pairs. The name of an
// uploaded file is written as "file:name".
func (e *transferEnv) send(from, to *users.User, fields ...string) int {
	e.t.Helper()

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("to", strconv.FormatUint(uint64(to.ID), 10))
	for i := 0; i < len(fields); i += 2 {
		if name, ok := strings.CutPrefix(fields[i], "file:"); ok {
			part, err := form.CreateFormFile("file", name)
			if err != nil {
				e.t.Fatal(err)
			}
			_, _ = part.Write([]byte(fields[i+1]))
			continue
		}
		_ = form.WriteField(fields[i], fields[i+1])
	}
	_ = form.Close()

	return e.do(transferPostHandler, from, http.MethodPost, form.FormDataContentType(), body.String()).Code
}

func (e *transferEnv) inbox(u *users.User) []transfer.Transfer {
	e.t.Helper()

	rec := e.do(transferListHandler, u, http.MethodGet, "", "")
	if rec.Code != http.StatusOK {
		e.t.Fatalf("inbox: got status %d", rec.Code)
	}
	var list []transfer.Transfer
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		e.t.Fatal(err)
	}
	return list
}

func TestTransferDelivers(t *testing.T) {
	t.Parallel()
	e := newTransferEnv(t)
	alice, bob, carol := e.user("alice", senderPerm), e.user("bob", senderPerm), e.user("carol", senderPerm)
	e.write("alice/a.txt", "stored")
	e.write("alice/dir/sub/b.txt", "nested")
	e.write("bob/Received/a.txt", "already here")

	if code := e.send(alice, bob, "message", " hi ", "path", "/a.txt", "path", "/dir", "file:c.txt", "uploaded"); code != http.StatusOK {
		t.Fatalf("got status %d", code)
	}

	e.expect("bob/Received/a.txt", "already here")
	e.expect("bob/Received/a(1).txt", "stored")
	e.expect("bob/Received/dir/sub/b.txt", "nested")
	e.expect("bob/Received/c.txt", "uploaded")
	e.expect("alice/a.txt", "stored")

	inbox := e.inbox(bob)
	if len(inbox) != 1 || inbox[0].From != "alice" || inbox[0].Message != "hi" || inbox[0].Read || len(inbox[0].Files) != 3 {
		t.Fatalf("unexpected inbox: %+v", inbox)
	}
	if f := inbox[0].Files[0]; f.Path != "/Received/a(1).txt" || f.Size != 6 || f.IsDir {
		t.Fatalf("unexpected file: %+v", f)
	}
	if f := inbox[0].Files[1]; !f.IsDir || f.Size != 6 {
		t.Fatalf("unexpected directory: %+v", f)
	}
	if len(e.inbox(alice)) != 0 || len(e.inbox(carol)) != 0 {
		t.Fatal("the message is visible to somebody else")
	}

	// Only the recipient can mark it as read.
	body := `{"ids":[` + strconv.FormatUint(uint64(inbox[0].ID), 10) + `]}`
	e.do(transferReadHandler, carol, http.MethodPost, "", body)
	if e.inbox(bob)[0].Read {
		t.Fatal("another user marked the message as read")
	}
	e.do(transferReadHandler, bob, http.MethodPost, "", body)
	if !e.inbox(bob)[0].Read {
		t.Fatal("the message was not marked as read")
	}

	// The most recent message comes first.
	if code := e.send(alice, bob, "path", "/a.txt"); code != http.StatusOK {
		t.Fatalf("got status %d", code)
	}
	if inbox = e.inbox(bob); len(inbox) != 2 || inbox[0].Read || !inbox[1].Read {
		t.Fatalf("unexpected order: %+v", inbox)
	}
}

func TestTransferUploadNameIsConfined(t *testing.T) {
	t.Parallel()
	e := newTransferEnv(t)
	alice, bob := e.user("alice", senderPerm), e.user("bob", senderPerm)

	if code := e.send(alice, bob, "file:../../evil.txt", "x"); code != http.StatusOK {
		t.Fatalf("got status %d", code)
	}
	e.expect("bob/Received/evil.txt", "x")
}

func TestTransferRejected(t *testing.T) {
	t.Parallel()

	noPerm := func(change func(*users.Permissions)) users.Permissions {
		perm := senderPerm
		change(&perm)
		return perm
	}

	tests := map[string]struct {
		from, to         users.Permissions
		denyFrom, denyTo string
		fields           []string
		expected         int
	}{
		"sender cannot share":       {from: noPerm(func(p *users.Permissions) { p.Share = false }), to: senderPerm, expected: http.StatusForbidden},
		"sender cannot download":    {from: noPerm(func(p *users.Permissions) { p.Download = false }), to: senderPerm, expected: http.StatusForbidden},
		"sender cannot create":      {from: noPerm(func(p *users.Permissions) { p.Create = false }), to: senderPerm, expected: http.StatusForbidden},
		"recipient cannot create":   {from: senderPerm, to: noPerm(func(p *users.Permissions) { p.Create = false }), expected: http.StatusNotFound},
		"rule of sender":            {from: senderPerm, to: senderPerm, denyFrom: "/a.txt", expected: http.StatusForbidden},
		"rule of sender, nested":    {from: senderPerm, to: senderPerm, denyFrom: "/dir/secret.txt", fields: []string{"path", "/dir"}, expected: http.StatusForbidden},
		"rule of recipient":         {from: senderPerm, to: senderPerm, denyTo: "/Received", expected: http.StatusForbidden},
		"rule of recipient, nested": {from: senderPerm, to: senderPerm, denyTo: "/Received/dir/secret.txt", fields: []string{"path", "/dir"}, expected: http.StatusForbidden},
		"root":                      {from: senderPerm, to: senderPerm, fields: []string{"path", "/"}, expected: http.StatusForbidden},
		"escape":                    {from: senderPerm, to: senderPerm, fields: []string{"path", "/link.txt"}, expected: http.StatusForbidden},
		"nothing":                   {from: senderPerm, to: senderPerm, fields: []string{"message", "hi"}, expected: http.StatusBadRequest},
		"later file is missing":     {from: senderPerm, to: senderPerm, fields: []string{"path", "/a.txt", "path", "/none"}, expected: http.StatusNotFound},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newTransferEnv(t)

			var denyFrom, denyTo []string
			if tt.denyFrom != "" {
				denyFrom = []string{tt.denyFrom}
			}
			if tt.denyTo != "" {
				denyTo = []string{tt.denyTo}
			}
			alice, bob := e.user("alice", tt.from, denyFrom...), e.user("bob", tt.to, denyTo...)
			e.write("alice/a.txt", "a")
			e.write("alice/dir/secret.txt", "secret")
			e.write("outside.txt", "outside")
			if err := os.Symlink(filepath.Join(e.root, "outside.txt"), filepath.Join(e.root, "alice", "link.txt")); err != nil {
				t.Fatal(err)
			}

			if tt.fields == nil {
				tt.fields = []string{"path", "/a.txt"}
			}
			if code := e.send(alice, bob, tt.fields...); code != tt.expected {
				t.Fatalf("expected status %d, got %d", tt.expected, code)
			}
			e.expectNothing(bob)
		})
	}
}

// The recipient's scope can be inside of the directory being sent.
func TestTransferIntoItself(t *testing.T) {
	t.Parallel()
	e := newTransferEnv(t)
	alice := e.user("alice", senderPerm)
	bob := &users.User{Username: "bob", Password: "pw", Scope: "/alice/home/bob", Perm: senderPerm}
	if err := e.st.Users.Save(bob); err != nil {
		t.Fatal(err)
	}
	e.write("alice/home/bob/b.txt", "b")

	if code := e.send(alice, bob, "path", "/home"); code != http.StatusOK {
		t.Fatalf("got status %d", code)
	}
	e.expect("alice/home/bob/Received/home/bob/b.txt", "b")
}

func TestTransferRecipients(t *testing.T) {
	t.Parallel()
	e := newTransferEnv(t)
	alice := e.user("alice", senderPerm)
	e.user("bob", senderPerm)
	e.user("readonly", users.Permissions{Download: true})

	rec := e.do(transferRecipientsHandler, alice, http.MethodGet, "", "")
	// Compare the raw body: nothing else about the users can be exposed.
	if expected := `[{"id":2,"username":"bob"}]`; rec.Body.String() != expected {
		t.Fatalf("expected %s, got %s", expected, rec.Body.String())
	}
}
