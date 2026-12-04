package services

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/goravel/framework/support/carbon"
)

// A running server announces itself in the locks table ("instance:<host>:
// <pid>"), refreshed every instanceBeat. Commands that must not run beside
// a live app (app:restore) look for these rows. A server that died stops
// counting once its row expires (instanceTTL).
const (
	instancePrefix = "instance:"
	instanceBeat   = 30 * time.Second
	instanceTTL    = 90 * time.Second
)

// StartInstanceBeat announces this process until stop is closed, then
// withdraws the announcement; done closes once it has.
func StartInstanceBeat(stop <-chan struct{}) (done <-chan struct{}) {
	host, _ := os.Hostname()
	lock := NewDBLock(fmt.Sprintf("%s%s:%d", instancePrefix, host, os.Getpid()), instanceTTL)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		lock.Get()
		ticker := time.NewTicker(instanceBeat)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				lock.Release()
				return
			case <-ticker.C:
				if !lock.Extend() {
					lock.Get()
				}
			}
		}
	}()

	return finished
}

// RunningInstances names the servers that announced themselves recently.
func RunningInstances() ([]string, error) {
	var rows []struct{ Name string }
	if err := facades.Orm().Query().Table("locks").Select("name").Where("name LIKE ?", instancePrefix+"%").
		Where("expires_at >= ?", carbon.NewDateTime(carbon.Now())).OrderBy("name").Get(&rows); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, strings.TrimPrefix(row.Name, instancePrefix))
	}

	return names, nil
}
