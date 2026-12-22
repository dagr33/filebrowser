package cmd

import (
	"path/filepath"
	"testing"

	"github.com/asdine/storm/v3"
	"github.com/spf13/viper"

	"github.com/filebrowser/filebrowser/v2/storage/bolt"
)

func TestQuickSetupSignup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		signup bool
	}{
		{"default keeps signup off", false},
		{"signup enables per-user home dirs", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := storm.Open(filepath.Join(t.TempDir(), "filebrowser.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			st, err := bolt.NewStorage(db)
			if err != nil {
				t.Fatal(err)
			}

			v := viper.New()
			v.Set("username", "admin")
			v.Set("signup", tc.signup)

			if err := quickSetup(v, st); err != nil {
				t.Fatal(err)
			}

			set, err := st.Settings.Get()
			if err != nil {
				t.Fatal(err)
			}

			if set.Signup != tc.signup {
				t.Errorf("Signup = %t, want %t", set.Signup, tc.signup)
			}
			// Open registration must never share the server root between users.
			if set.CreateUserDir != tc.signup {
				t.Errorf("CreateUserDir = %t, want %t", set.CreateUserDir, tc.signup)
			}
		})
	}
}
