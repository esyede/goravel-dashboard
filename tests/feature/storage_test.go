package feature

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"goravel/app/services"
	"goravel/tests"
)

type StorageTestSuite struct {
	tests.FeatureSuite
}

func TestStorageTestSuite(t *testing.T) {
	suite.Run(t, new(StorageTestSuite))
}

func (s *StorageTestSuite) TearDownTest() {
	services.UploadDisk = ""
}

// A disk that is not set up (s3 without AWS_*) or not defined is an error,
// never a panic, and an upload to it fails cleanly.
func (s *StorageTestSuite) TestMisconfiguredDiskIsAnError() {
	_, err := services.Disk("s3")
	s.Error(err)
	_, err = services.Disk("missing")
	s.Error(err)

	services.UploadDisk = "s3"
	_, err = services.StoreNewsImage(pngBytes())
	s.Error(err)
}

// Uploads land under their folder on the uploads disk, and a name can never
// leave it.
func (s *StorageTestSuite) TestUploadKeysStayInTheirFolder() {
	s.Equal("kyc/a.bin", services.UploadKey(services.KYCFolder, "a.bin"))
	s.Equal("banners/passwd", services.UploadKey(services.BannerFolder, "../../etc/passwd"))
	s.Equal("news-images/x.png", services.UploadKey(services.NewsImageFolder, "/x.png"))
}
