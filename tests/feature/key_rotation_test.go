package feature

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/suite"

	"goravel/app/models"
	"goravel/app/services"
	"goravel/app/support"
	"goravel/tests"
)

type KeyRotationTestSuite struct {
	tests.FeatureSuite
	oldKey string
	files  []string
}

const rotatedKey = "NEWKEY0123456789abcdefghijklmnop" // 32 bytes

func TestKeyRotationTestSuite(t *testing.T) {
	suite.Run(t, new(KeyRotationTestSuite))
}

func (s *KeyRotationTestSuite) SetupTest() {
	s.TruncateAllTables()
	s.oldKey = facades.Config().GetString("app.key")
	s.files = nil
}

func (s *KeyRotationTestSuite) TearDownTest() {
	for _, path := range s.files {
		_ = os.Remove(path)
	}
}

// seed stores one of each kind of encrypted data under the current key:
// a secret setting, three users with 2FA, and a KYC submission's photos.
func (s *KeyRotationTestSuite) seed() {
	s.Empty(services.NewSettingsService().Update(map[string]string{"tripay.api_key": "DEV-api-key"}))
	twoFactor := services.NewTwoFactorService()
	for _, email := range []string{"a@example.com", "b@example.com", "c@example.com"} {
		user := s.User(email, email)
		secret, _, err := twoFactor.Setup(user, email)
		s.Require().Nil(err)
		code, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
		_, err = twoFactor.Confirm(user, code)
		s.Require().Nil(err)
	}
	s.Require().Nil(os.MkdirAll(services.KYCDir, 0o755))
	names := []string{}
	for _, kind := range []string{"document", "selfie"} {
		sealed, err := support.EncryptFile("kyc", []byte("photo-"+kind))
		s.Require().Nil(err)
		name := "rotation-test-" + kind + ".bin"
		path := filepath.Join(services.KYCDir, name)
		s.Require().Nil(os.WriteFile(path, sealed, 0o600))
		s.files = append(s.files, path)
		names = append(names, name)
	}
	user := s.User("Kyc", "kyc@example.com")
	s.Nil(facades.Orm().Query().Create(&models.KycSubmission{UserID: user.ID, Status: models.KYCPending,
		DocumentFile: names[0], DocumentMime: "image/png", SelfieFile: names[1], SelfieMime: "image/png",
		CreatedAt: carbon.NewDateTime(carbon.Now())}))
}

// The explicit-key cipher reads and writes Goravel's own format.
func (s *KeyRotationTestSuite) TestCipherMatchesGoravel() {
	cipher, err := support.NewKeyCipher(s.oldKey)
	s.Require().Nil(err)
	sealed, err := facades.Crypt().EncryptString("hello")
	s.Nil(err)
	plain, err := cipher.DecryptString(sealed)
	s.Nil(err)
	s.Equal("hello", plain)
	mine, err := cipher.EncryptString("world")
	s.Nil(err)
	back, err := facades.Crypt().DecryptString(mine)
	s.Nil(err)
	s.Equal("world", back)
}

func (s *KeyRotationTestSuite) TestRotatesInBatchesAndCanRunAgain() {
	s.seed()
	rotation := &services.KeyRotation{Old: s.oldKey, New: rotatedKey, Batch: 1, Pause: time.Millisecond}
	result, err := rotation.Run()
	s.Require().Nil(err)
	s.Equal(1, result["settings"].Rotated)
	s.Equal(3, result["users"].Rotated, "batch of 1 still walks every row")
	s.Equal(2, result["kyc_files"].Rotated)

	// Everything opens with the new key only.
	next, _ := support.NewKeyCipher(rotatedKey)
	var row models.Setting
	s.Nil(facades.Orm().Query().Where("key", "tripay.api_key").FirstOrFail(&row))
	var sealed string
	s.Nil(jsonString(row.Value, &sealed))
	plain, err := next.DecryptString(sealed)
	s.Nil(err)
	s.Equal("DEV-api-key", plain)
	var users []models.User
	s.Nil(facades.Orm().Query().Where("totp_secret <> ''").Get(&users))
	for _, user := range users {
		_, err := next.DecryptString(user.TOTPSecret)
		s.Nil(err, user.Email)
		_, err = facades.Crypt().DecryptString(user.TOTPSecret)
		s.NotNil(err, "the old key no longer opens it")
	}
	data, err := os.ReadFile(s.files[0])
	s.Nil(err)
	photo, err := support.DecryptFileWithKey(rotatedKey, "kyc", data)
	s.Nil(err)
	s.Equal("photo-document", string(photo))

	// A second run (e.g. after the restart) changes nothing.
	again, err := (&services.KeyRotation{Old: s.oldKey, New: rotatedKey}).Run()
	s.Require().Nil(err)
	s.Equal(0, again["users"].Rotated)
	s.Equal(3, again["users"].Current)
	s.Equal(2, again["kyc_files"].Current)
}

// A wrong OLD_APP_KEY stops before anything is written; a dry run counts
// without writing.
func (s *KeyRotationTestSuite) TestWrongOldKeyAndDryRunWriteNothing() {
	s.seed()
	var before models.User
	s.Nil(facades.Orm().Query().Where("email", "a@example.com").FirstOrFail(&before))

	_, err := (&services.KeyRotation{Old: "WRONGKEY0123456789abcdefghijklmn", New: rotatedKey}).Run()
	s.ErrorIs(err, services.ErrRotationOldKey)
	_, err = (&services.KeyRotation{Old: s.oldKey, New: s.oldKey}).Run()
	s.ErrorIs(err, services.ErrRotationSameKey)
	_, err = (&services.KeyRotation{Old: s.oldKey, New: "short"}).Run()
	s.NotNil(err)

	result, err := (&services.KeyRotation{Old: s.oldKey, New: rotatedKey, DryRun: true}).Run()
	s.Require().Nil(err)
	s.Equal(3, result["users"].Rotated)

	var after models.User
	s.Nil(facades.Orm().Query().Where("email", "a@example.com").FirstOrFail(&after))
	s.Equal(before.TOTPSecret, after.TOTPSecret)
	_, err = facades.Crypt().DecryptString(after.TOTPSecret)
	s.Nil(err, "still under the current key")
	data, _ := os.ReadFile(s.files[0])
	_, err = support.DecryptFile("kyc", data)
	s.Nil(err)
}

func jsonString(raw models.JSON, out *string) error {
	return json.Unmarshal([]byte(raw), out)
}
