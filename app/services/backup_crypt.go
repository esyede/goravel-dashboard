package services

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/goravel/framework/facades"
)

// A stored archive is its zip sealed in chunks, so whoever can read or write
// the backup disk can neither read the data nor slip rows into a restore:
//
//	header: magic "BKENC\0\0\x01" (8 bytes) || nonce prefix (7 random bytes)
//	then:   the zip in 64 KiB chunks, each AES-256-GCM sealed (+16-byte tag)
//	nonce:  prefix || chunk counter (4 bytes, big endian, from 0) || 1 on the
//	        final chunk, else 0
//	aad:    the 15 header bytes, for every chunk
//
// The final chunk is shorter than 64 KiB (empty when the zip fills its last
// chunk exactly), so a cut, reordered or edited archive fails to open. The
// key is HMAC-SHA256(APP_KEY, "backup-archive"): losing APP_KEY loses the
// backups.

var backupMagic = []byte("BKENC\x00\x00\x01")

const (
	backupNoncePrefix = 7
	backupHeaderSize  = 8 + backupNoncePrefix
	backupChunkSize   = 64 << 10
	backupTagSize     = 16
	backupKeyLabel    = "backup-archive"
)

var (
	// ErrBackupUnencrypted: a plain zip, which anyone with write access to
	// the backup disk could have made; restored only when asked for.
	ErrBackupUnencrypted = errors.New("the backup is a plain zip, not an encrypted archive: nothing proves it was not edited (pass --allow-unencrypted to restore it anyway)")
	// ErrBackupSeal: the archive was cut, edited, or sealed under another key.
	ErrBackupSeal = errors.New("the backup archive is damaged, was edited, or was made with another APP_KEY")
)

func backupArchiveKey(appKey string) []byte {
	mac := hmac.New(sha256.New, []byte(appKey))
	mac.Write([]byte(backupKeyLabel))

	return mac.Sum(nil)
}

// backupKeys are the APP_KEYs an archive may be sealed under: the current
// one, then OLD_APP_KEY (set while rotating, see app:rotate-key).
func backupKeys() []string {
	keys := []string{facades.Config().GetString("app.key")}
	if old := os.Getenv("OLD_APP_KEY"); old != "" && old != keys[0] {
		keys = append(keys, old)
	}

	return keys
}

func backupAEAD(appKey string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(backupArchiveKey(appKey))
	if err != nil {
		return nil, err
	}

	return cipher.NewGCM(block)
}

func backupNonce(header []byte, counter uint32, final bool) []byte {
	nonce := make([]byte, 12)
	copy(nonce, header[8:backupHeaderSize])
	binary.BigEndian.PutUint32(nonce[backupNoncePrefix:], counter)
	if final {
		nonce[11] = 1
	}

	return nonce
}

// sealBackup writes src, sealed under appKey, to dst.
func sealBackup(dst io.Writer, src io.Reader, appKey string) error {
	aead, err := backupAEAD(appKey)
	if err != nil {
		return err
	}
	header := make([]byte, backupHeaderSize)
	copy(header, backupMagic)
	if _, err := rand.Read(header[8:]); err != nil {
		return err
	}
	if _, err := dst.Write(header); err != nil {
		return err
	}
	plain := make([]byte, backupChunkSize)
	sealed := make([]byte, 0, backupChunkSize+backupTagSize)
	for counter := uint32(0); ; counter++ {
		n, err := io.ReadFull(src, plain)
		final := err == io.EOF || err == io.ErrUnexpectedEOF
		if err != nil && !final {
			return err
		}
		sealed = aead.Seal(sealed[:0], backupNonce(header, counter, final), plain[:n], header)
		if _, err := dst.Write(sealed); err != nil {
			return err
		}
		if final {
			return nil
		}
		if counter == ^uint32(0) {
			return errors.New("backup archive too large")
		}
	}
}

// openBackup writes the zip sealed in src to dst, trying each key; it
// fails unless every chunk opens, in order, up to a final one.
func openBackup(dst io.Writer, src io.Reader, appKeys []string) error {
	reader := bufio.NewReaderSize(src, backupChunkSize+backupTagSize)
	header := make([]byte, backupHeaderSize)
	if _, err := io.ReadFull(reader, header); err != nil || !bytes.Equal(header[:8], backupMagic) {
		return ErrBackupSeal
	}
	var aead cipher.AEAD
	sealed := make([]byte, backupChunkSize+backupTagSize)
	plain := make([]byte, 0, backupChunkSize)
	for counter := uint32(0); ; counter++ {
		n, err := io.ReadFull(reader, sealed)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return err
		}
		if n < backupTagSize {
			return ErrBackupSeal // cut before a final chunk
		}
		final := n < len(sealed)
		if !final {
			_, err := reader.Peek(1)
			final = err == io.EOF
		}
		nonce := backupNonce(header, counter, final)
		var openErr error
		if aead == nil {
			openErr = ErrBackupSeal
			for _, key := range appKeys {
				candidate, err := backupAEAD(key)
				if err != nil {
					continue
				}
				if plain, openErr = candidate.Open(plain[:0], nonce, sealed[:n], header); openErr == nil {
					aead = candidate
					break
				}
			}
		} else {
			plain, openErr = aead.Open(plain[:0], nonce, sealed[:n], header)
		}
		if openErr != nil {
			return ErrBackupSeal
		}
		if _, err := dst.Write(plain); err != nil {
			return err
		}
		if final {
			return nil
		}
	}
}

// sealBackupFile seals the zip at path into path+".sealed" and returns it.
func sealBackupFile(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	sealed := path + ".sealed"
	out, err := os.OpenFile(sealed, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	writer := bufio.NewWriter(out)
	if err := sealBackup(writer, in, facades.Config().GetString("app.key")); err != nil {
		_ = out.Close()
		return "", fmt.Errorf("backup seal: %w", err)
	}
	if err := writer.Flush(); err != nil {
		_ = out.Close()
		return "", err
	}

	return sealed, out.Close()
}

// Unseal gives the plain zip of the archive at path: an encrypted archive
// is opened (every chunk authenticated) into dir; a plain zip (an older
// backup, or a download) is returned as is only when allowPlain.
func (r *BackupService) Unseal(path, dir string, allowPlain bool) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	head := make([]byte, len(backupMagic))
	n, _ := io.ReadFull(in, head)
	switch {
	case bytes.Equal(head[:n], backupMagic):
	case n >= 2 && head[0] == 'P' && head[1] == 'K':
		if !allowPlain {
			return "", ErrBackupUnencrypted
		}
		return path, nil
	default:
		return "", errors.New("not a backup archive")
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	plain, err := os.CreateTemp(dir, "unsealed-*.zip")
	if err != nil {
		return "", err
	}
	writer := bufio.NewWriter(plain)
	err = openBackup(writer, in, backupKeys())
	if err == nil {
		err = writer.Flush()
	}
	if cerr := plain.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(plain.Name())
		return "", err
	}

	return filepath.Clean(plain.Name()), nil
}
