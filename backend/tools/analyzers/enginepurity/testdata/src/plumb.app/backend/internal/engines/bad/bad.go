package bad

import (
	"math/rand" // want `engine package imports "math/rand"`
	"net/http"  // want `engine package imports "net/http"`
	"os"        // want `engine package imports "os"`
	"time"      // want `engine package imports "time"`

	"plumb.app/backend/internal/git"   // want `engine package imports "plumb.app/backend/internal/git"`
	"plumb.app/backend/internal/store" // want `engine package imports "plumb.app/backend/internal/store"`
)

// Impure uses everything it should not.
func Impure() (int, time.Time, string, string) {
	store.Write()
	git.Run()
	return rand.Int(), time.Now(), os.Getenv("HOME"), http.MethodGet // want `engine code calls time.Now`
}
