package services

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"

	"goravel/app/support"
)

// DBLock is a named lock in the locks table, held by one owner until it is
// released or expires. Cache locks only work across instances on a shared
// cache store (redis); on the default memory store each instance has its
// own, so two instances could run the same backup at once and one's cleanup
// delete the other's files. The database is shared by every instance.
type DBLock struct {
	name  string
	owner string
	ttl   time.Duration
}

// NewDBLock prepares a lock; nothing is taken until Get.
func NewDBLock(name string, ttl time.Duration) *DBLock {
	var raw [16]byte
	_, _ = rand.Read(raw[:])

	return &DBLock{name: name, owner: hex.EncodeToString(raw[:]), ttl: ttl}
}

// Get takes the lock; false while another owner holds an unexpired one. An
// expired lock (its holder died) is taken over.
func (l *DBLock) Get() bool {
	now := carbon.Now()
	query := facades.Orm().Query()
	if _, err := query.Table("locks").Where("name", l.name).Where("expires_at < ?", carbon.NewDateTime(now)).Delete(); err != nil {
		facades.Log().Error("lock " + l.name + ": " + err.Error())
		return false
	}

	// The primary key on name makes the insert the arbiter: of two
	// instances racing here, exactly one row goes in.
	_, err := facades.DB().Table("locks").Insert(map[string]any{
		"name":       l.name,
		"owner":      l.owner,
		"expires_at": carbon.NewDateTime(now.Copy().AddSeconds(int(l.ttl.Seconds()))),
	})

	if err != nil && !support.UniqueViolation(err) {
		facades.Log().Error("lock " + l.name + ": " + err.Error())
	}

	return err == nil
}

// Extend renews the lock for another ttl; false when this owner no longer
// holds it (it expired and was taken over or released).
func (l *DBLock) Extend() bool {
	result, err := facades.Orm().Query().Table("locks").Where("name", l.name).Where("owner", l.owner).
		Update("expires_at", carbon.NewDateTime(carbon.Now().AddSeconds(int(l.ttl.Seconds()))))

	return err == nil && result.RowsAffected > 0
}

// KeepAlive extends the lock every third of its ttl until stop is called:
// work longer than the ttl must not let another owner take the lock over.
func (l *DBLock) KeepAlive() (stop func()) {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(l.ttl / 3)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				if !l.Extend() {
					facades.Log().Error("lock " + l.name + ": lost while held")
				}
			}
		}
	}()
	var once sync.Once

	return func() { once.Do(func() { close(done) }) }
}

// Release gives the lock up if this owner still holds it.
func (l *DBLock) Release() {
	if _, err := facades.Orm().Query().Table("locks").Where("name", l.name).Where("owner", l.owner).Delete(); err != nil {
		facades.Log().Error("lock " + l.name + " release: " + err.Error())
	}
}

// DBLockHeld reports whether anyone holds the lock right now.
func DBLockHeld(name string) bool {
	count, err := facades.Orm().Query().Table("locks").Where("name", name).
		Where("expires_at >= ?", carbon.NewDateTime(carbon.Now())).Count()

	return err == nil && count > 0
}
