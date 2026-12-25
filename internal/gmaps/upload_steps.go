package gmaps

import (
	"path/filepath"
	"time"

	"github.com/thedavidweng/beli-cli/internal/export"
)

type uploadStagePlan struct {
	timeout     time.Duration
	maxAttempts int
	query       string
}

type uploadStepsPlan struct {
	addPhotos    uploadStagePlan
	scrollButton uploadStagePlan
	fileDialog   uploadStagePlan
	folderSelect uploadStagePlan
	postReady    uploadStagePlan
	confirmation uploadStagePlan
	windowClose  uploadStagePlan
}

type uploadPlacePlan struct {
	businessID     int
	photoDir       string
	folderName     string
	expectedPhotos int
}

func planUploadSteps() uploadStepsPlan {
	return uploadStepsPlan{
		addPhotos: uploadStagePlan{
			timeout:     10 * time.Second,
			maxAttempts: 18,
			query:       "Add photos & videos|Overview of|See photos",
		},
		scrollButton: uploadStagePlan{
			timeout:     1500 * time.Millisecond,
			maxAttempts: 5,
			query:       "Add photos & videos|Overview of",
		},
		fileDialog: uploadStagePlan{
			timeout:     4 * time.Second,
			maxAttempts: 12,
		},
		folderSelect: uploadStagePlan{
			timeout:     2500 * time.Millisecond,
			maxAttempts: 10,
			query:       "Where:|OKButton|jpg",
		},
		postReady: uploadStagePlan{
			timeout:     20 * time.Second,
			maxAttempts: 35,
			query:       "Post Editor dialog|Post|Remove media",
		},
		confirmation: uploadStagePlan{
			timeout:     20 * time.Second,
			maxAttempts: 35,
			query:       "earned points|See your posts|Done|Thank",
		},
		windowClose: uploadStagePlan{
			timeout:     800 * time.Millisecond,
			maxAttempts: 3,
		},
	}
}

func planUploadPlace(exportRoot string, place *export.PlaceExport) uploadPlacePlan {
	photoDir := filepath.Join(exportRoot, filepath.FromSlash(place.PhotoDir))
	return uploadPlacePlan{
		businessID:     place.BusinessID,
		photoDir:       photoDir,
		folderName:     filepath.Base(photoDir),
		expectedPhotos: len(place.Photos),
	}
}
