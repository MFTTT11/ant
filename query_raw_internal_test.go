package ant

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"
)

// A SQL file saved with a UTF-8 byte order mark has the mark stripped before
// the text reaches the database (#642).
func TestRawFileStripsUTF8BOM(t *testing.T) {
	files := fstest.MapFS{
		"bom.sql":   {Data: []byte("\xef\xbb\xbfSELECT 1")},
		"plain.sql": {Data: []byte("SELECT 1")},
	}

	withBOM := RawFile[int](nil, files, "bom.sql")
	require.NoError(t, withBOM.err)
	require.Equal(t, "SELECT 1", withBOM.query)

	plain := RawFile[int](nil, files, "plain.sql")
	require.NoError(t, plain.err)
	require.Equal(t, "SELECT 1", plain.query)
}
