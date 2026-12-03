package appimport

import (
	"fmt"
	"io"
	"os"

	"davish/internal/apperr"
)

// readImportFile reads the file the user chose to import, at most limit
// bytes. what names it in the errors ("Tabby config"); no error carries the
// file's content.
func readImportFile(path, what string, limit int64) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // a file the user chose to import
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, "cannot open the "+what, err)
	}
	defer f.Close() //nolint:errcheck // read-only
	st, err := f.Stat()
	if err != nil {
		return nil, apperr.Wrap(apperr.NotFound, "cannot open the "+what, err)
	}
	if st.IsDir() {
		return nil, apperr.New(apperr.InvalidInput, "choose the "+what+" file, not its folder")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, apperr.Wrap(apperr.Internal, "cannot read the "+what, err)
	}
	if int64(len(data)) > limit {
		clear(data)
		return nil, apperr.New(apperr.InvalidInput, fmt.Sprintf("the %s is larger than %d MB", what, limit>>20))
	}
	return data, nil
}
