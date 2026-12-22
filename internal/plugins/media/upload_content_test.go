package media

import (
	"context"
	"net/http"
	"testing"
)

// The bytes must be what the upload says they are. A sound file is used here
// because a picture is also decoded later, which would mask a missing check.
func TestUpload_RefusesContentThatIsNotItsDeclaredType(t *testing.T) {
	svc := newTestMediaService(&mockMediaRepo{
		createFn: func(context.Context, *MediaFile) error {
			t.Error("a mismatched file was recorded")
			return nil
		},
	})
	svc.mediaPath = t.TempDir()
	data := []byte("<html><script>alert(1)</script></html>")
	_, err := svc.Upload(context.Background(), UploadInput{
		UploadedBy: "u1", OriginalName: "song.mp3", MimeType: "audio/mpeg",
		FileBytes: data, FileSize: int64(len(data)),
	})
	assertMediaAppError(t, err, http.StatusBadRequest)
}
