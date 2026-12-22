package fbhttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	gopath "path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/afero"

	fberrors "github.com/filebrowser/filebrowser/v2/errors"
	"github.com/filebrowser/filebrowser/v2/transfer"
	"github.com/filebrowser/filebrowser/v2/users"
)

const (
	// receivedDir is the directory, in the recipient's scope, where the files
	// sent by other users are delivered.
	receivedDir = "/Received"

	maxTransferFieldSize   = 64 << 10 // 64 KiB
	maxTransferMessageSize = 1000     // characters
	maxTransferFiles       = 1000
	maxTransferList        = 100
)

type transferRecipient struct {
	ID       uint   `json:"id"`
	Username string `json:"username"`
}

// withSender only lets through users that may hand out content (share and
// download) and add content to the server (create), as sending does both.
func withSender(fn handleFunc) handleFunc {
	return withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
		if !d.user.Perm.Share || !d.user.Perm.Download || !d.user.Perm.Create {
			return http.StatusForbidden, nil
		}

		return fn(w, r, d)
	})
}

// canReceive reports whether from may send files to the user to. Users that
// are not allowed to have new files in their scope cannot be sent any.
func canReceive(from, to *users.User) bool {
	return from.ID != to.ID && to.Perm.Create
}

// transferRecipientsHandler lists the users the current one can send files to.
// It is available to non-admins, so it must expose nothing but their names.
var transferRecipientsHandler = withSender(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	all, err := d.store.Users.Gets(d.server.Root, d.server.FollowExternalSymlinks)
	if err != nil {
		return http.StatusInternalServerError, err
	}

	recipients := []transferRecipient{}
	for _, u := range all {
		if canReceive(d.user, u) {
			recipients = append(recipients, transferRecipient{ID: u.ID, Username: u.Username})
		}
	}

	sort.Slice(recipients, func(i, j int) bool {
		return strings.ToLower(recipients[i].Username) < strings.ToLower(recipients[j].Username)
	})

	return renderJSON(w, r, recipients)
})

var transferListHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	transfers, err := d.store.Transfer.FindByRecipient(d.user.ID, maxTransferList)
	if err != nil {
		return http.StatusInternalServerError, err
	}

	return renderJSON(w, r, transfers)
})

var transferReadHandler = withUser(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	var body struct {
		IDs []uint `json:"ids"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxTransferFieldSize)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return http.StatusBadRequest, err
	}

	err := d.store.Transfer.MarkRead(d.user.ID, body.IDs)
	return errToStatus(err), err
})

// transferPostHandler sends files to another user. The body is a multipart
// form, consumed as a stream, made of these parts:
//
//   - to: the ID of the recipient. It must come before any path or file.
//   - message: an optional text.
//   - path: a file or directory of the sender to send. Can be repeated.
//   - file: an uploaded file to send. Can be repeated.
//
// Either everything is delivered or nothing is.
var transferPostHandler = withSender(func(w http.ResponseWriter, r *http.Request, d *data) (int, error) {
	form, err := r.MultipartReader()
	if err != nil {
		return http.StatusBadRequest, err
	}

	var dl *delivery
	message := ""
	sent := false
	defer func() {
		if dl != nil && !sent {
			dl.rollback()
		}
	}()

	for {
		part, err := form.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return http.StatusBadRequest, err
		}

		name := part.FormName()
		if (name == "path" || name == "file") && dl == nil {
			return http.StatusBadRequest, errors.New("the recipient must come first")
		}

		if name == "file" {
			if err := dl.upload(part.FileName(), part); err != nil {
				return errToStatus(err), err
			}
			continue
		}

		value, err := readTransferField(part)
		if err != nil {
			return http.StatusBadRequest, err
		}

		switch name {
		case "to":
			if dl != nil {
				return http.StatusBadRequest, errors.New("only one recipient is allowed")
			}
			recipient, err := getRecipient(d, value)
			if err != nil {
				return errToStatus(err), err
			}
			dl = newDelivery(r, d, recipient)
		case "message":
			message = strings.TrimSpace(value)
			if utf8.RuneCountInString(message) > maxTransferMessageSize {
				return http.StatusBadRequest, errors.New("the message is too long")
			}
		case "path":
			if err := dl.copy(value); err != nil {
				return errToStatus(err), err
			}
		}
	}

	if dl == nil || len(dl.files) == 0 {
		return http.StatusBadRequest, errors.New("nothing to send")
	}

	err = d.store.Transfer.Save(&transfer.Transfer{
		FromID:  d.user.ID,
		From:    d.user.Username,
		ToID:    dl.to.user.ID,
		Message: message,
		Files:   dl.files,
		Created: time.Now().Unix(),
	})
	if err != nil {
		return http.StatusInternalServerError, err
	}

	sent = true
	return http.StatusOK, nil
})

func readTransferField(part io.Reader) (string, error) {
	value, err := io.ReadAll(io.LimitReader(part, maxTransferFieldSize+1))
	if err != nil {
		return "", err
	}
	if len(value) > maxTransferFieldSize {
		return "", errors.New("form field is too long")
	}
	return string(value), nil
}

func getRecipient(d *data, value string) (*users.User, error) {
	id, err := strconv.ParseUint(value, 10, 0)
	if err != nil {
		return nil, fmt.Errorf("invalid recipient: %w", fberrors.ErrInvalidRequestParams)
	}

	u, err := d.store.Users.Get(d.server.Root, d.server.FollowExternalSymlinks, uint(id))
	if err != nil {
		return nil, err
	}
	if !canReceive(d.user, u) {
		return nil, fberrors.ErrNotExist
	}
	return u, nil
}

// delivery writes files into the recipient's scope, keeping track of them.
type delivery struct {
	r     *http.Request
	from  *data
	to    *data // evaluates the rules of the recipient
	files []transfer.File
}

func newDelivery(r *http.Request, from *data, recipient *users.User) *delivery {
	return &delivery{
		r:    r,
		from: from,
		to: &data{
			Runner:   from.Runner,
			settings: from.settings,
			server:   from.server,
			store:    from.store,
			user:     recipient,
		},
	}
}

func (dl *delivery) rollback() {
	for _, f := range dl.files {
		if err := dl.to.user.Fs.RemoveAll(f.Path); err != nil {
			log.Printf("WARNING: failed to remove %s after a failed transfer: %s", f.Path, err)
		}
	}
}

// upload delivers content as a new file called name.
func (dl *delivery) upload(name string, content io.Reader) error {
	return dl.add(name, false, func(_ string, file afero.File) (int64, error) {
		return io.Copy(file, content)
	})
}

type transferEntry struct {
	rel   string
	isDir bool
}

// copy delivers a copy of a file or directory of the sender.
func (dl *delivery) copy(src string) error {
	src = slashClean(src)
	if src == "/" || !dl.from.Check(src) {
		return fberrors.ErrPermissionDenied
	}

	// List the whole tree before writing anything: the recipient's scope may be
	// inside src, in which case the copy would otherwise feed on itself.
	entries, err := dl.list(src)
	if err != nil {
		return err
	}

	return dl.add(gopath.Base(src), entries[0].isDir, func(dst string, file afero.File) (int64, error) {
		if file != nil {
			return dl.copyContent(src, file)
		}

		var total int64
		for _, entry := range entries[1:] {
			target := gopath.Join(dst, entry.rel)
			if !dl.to.CheckRules(target) {
				return total, fberrors.ErrPermissionDenied
			}

			if entry.isDir {
				if err := dl.to.user.Fs.Mkdir(target, dl.to.settings.DirMode); err != nil {
					return total, err
				}
				continue
			}

			size, err := dl.copyFile(gopath.Join(src, entry.rel), target)
			total += size
			if err != nil {
				return total, err
			}
		}
		return total, nil
	})
}

// list returns src, first, and all of its descendants.
func (dl *delivery) list(src string) ([]transferEntry, error) {
	fs := dl.from.user.Fs
	entries := []transferEntry{}

	err := afero.Walk(fs, src, func(fPath string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err := dl.r.Context().Err(); err != nil {
			return err
		}

		fPath = slashClean(fPath)
		if !dl.from.CheckRules(fPath) {
			return fberrors.ErrPermissionDenied
		}

		// Walk does not follow links, so look at what they point to.
		if info.Mode()&os.ModeSymlink != 0 {
			if info, err = fs.Stat(fPath); err != nil {
				return err
			}
			if info.IsDir() {
				return fmt.Errorf("cannot send a link to a directory: %w", fberrors.ErrInvalidRequestParams)
			}
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("cannot send a special file: %w", fberrors.ErrInvalidRequestParams)
		}

		entries = append(entries, transferEntry{
			rel:   strings.TrimPrefix(fPath, src),
			isDir: info.IsDir(),
		})
		return nil
	})

	return entries, err
}

func (dl *delivery) copyFile(src, dst string) (int64, error) {
	file, err := dl.to.user.Fs.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dl.to.settings.FileMode)
	if err != nil {
		return 0, err
	}

	size, err := dl.copyContent(src, file)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return size, err
}

func (dl *delivery) copyContent(src string, dst io.Writer) (int64, error) {
	if err := dl.r.Context().Err(); err != nil {
		return 0, err
	}

	in, err := dl.from.user.Fs.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()

	return io.Copy(dst, in)
}

// add creates name in the received directory, picking another name if it is
// taken, and calls fill to write its content. For directories, file is nil.
func (dl *delivery) add(name string, isDir bool, fill func(dst string, file afero.File) (int64, error)) error {
	if len(dl.files) >= maxTransferFiles {
		return fmt.Errorf("too many files: %w", fberrors.ErrInvalidRequestParams)
	}

	// The name of an uploaded file is chosen by the client.
	name = gopath.Base(slashClean(name))
	if name == "/" {
		return fmt.Errorf("invalid file name: %w", fberrors.ErrInvalidRequestParams)
	}

	fs := dl.to.user.Fs
	if err := fs.MkdirAll(receivedDir, dl.to.settings.DirMode); err != nil {
		return err
	}

	dst, file, err := dl.reserve(name, isDir)
	if err != nil {
		return err
	}

	// Track it right away, so that it is removed if anything fails from now on.
	dl.files = append(dl.files, transfer.File{Name: gopath.Base(dst), Path: dst, IsDir: isDir})

	var size int64
	err = dl.to.RunHook(func() error {
		var fillErr error
		size, fillErr = fill(dst, file)
		if file != nil {
			if closeErr := file.Close(); fillErr == nil {
				fillErr = closeErr
			}
		}
		return fillErr
	}, "upload", dst, "", dl.to.user)
	if err != nil {
		if file != nil {
			_ = file.Close() // a hook may have failed before the file was filled
		}
		return err
	}

	dl.files[len(dl.files)-1].Size = size
	return nil
}

// reserve atomically creates a file or directory that did not exist, so that
// a transfer never touches what the recipient already has, nor what another
// transfer is delivering at the same time.
func (dl *delivery) reserve(name string, isDir bool) (string, afero.File, error) {
	ext := filepath.Ext(name)
	if isDir {
		ext = ""
	}
	base := strings.TrimSuffix(name, ext)

	for i := 0; ; i++ {
		dst := gopath.Join(receivedDir, name)
		if i > 0 {
			dst = gopath.Join(receivedDir, fmt.Sprintf("%s(%d)%s", base, i, ext))
		}
		if !dl.to.CheckRules(dst) {
			return "", nil, fberrors.ErrPermissionDenied
		}

		var file afero.File
		var err error
		if isDir {
			err = dl.to.user.Fs.Mkdir(dst, dl.to.settings.DirMode)
		} else {
			file, err = dl.to.user.Fs.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dl.to.settings.FileMode)
		}
		if err == nil {
			return dst, file, nil
		}
		if !os.IsExist(err) {
			return "", nil, err
		}
	}
}
