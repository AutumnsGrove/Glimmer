package serve

import (
	"errors"
	"net/http"

	"github.com/AutumnsGrove/vesper/internal/update"
	"github.com/AutumnsGrove/vesper/internal/version"
)

// signal is the update handshake, or an unconfigured one when the app has no folder. A checkout has none,
// and every endpoint still answers honestly rather than failing on a missing pointer.
func (a *API) signal() *update.Signal {
	if a.Signal == nil {
		return update.New("")
	}
	return a.Signal
}

func (a *API) getSystem(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":            version.Version,
		"updates_configured": a.signal().Configured(),
	})
}

func (a *API) getUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, a.signal().State(a.now()))
}

func (a *API) postUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if err := a.signal().RequestCheck(); err != nil {
		a.updateError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"requested": "check"})
}

func (a *API) postUpdateApply(w http.ResponseWriter, r *http.Request) {
	if err := a.signal().RequestApply(); err != nil {
		a.updateError(w, err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"requested": "latest"})
}

// updateError says what the person can do, because every one of these is a configuration or timing problem
// rather than a bug in the request.
func (a *API) updateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, update.ErrNotConfigured):
		writeError(w, http.StatusServiceUnavailable,
			"updates are managed on the box: this app has no update folder (set VESPER_SIGNAL_DIR)")
	case errors.Is(err, update.ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable,
			"the update folder is not there: check that the container mounts update-signal (docs/INSTALL.md)")
	case errors.Is(err, update.ErrPending):
		writeError(w, http.StatusConflict,
			"an update is already requested or running; wait for it to finish")
	default:
		writeError(w, http.StatusInternalServerError, "the update folder could not be written")
	}
}
