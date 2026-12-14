package store

// AfterDeleteCommit lets a test run code between a delete's commit and the removal of its source.
func AfterDeleteCommit(f func()) { afterDeleteCommit = f }

// FailSourceRename makes moving a source aside fail with err, and returns what puts it back.
func FailSourceRename(err error) (restore func()) {
	old := renameSource
	renameSource = func(string, string) error { return err }
	return func() { renameSource = old }
}
