package scheduler

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/pocketbase/pocketbase/core"
	"github.com/pocketbase/pocketbase/tools/cron"
	"github.com/pocketbase/pocketbase/tools/filesystem"
)

const automaticBackupJobID = "__pbAutoBackup__"
const automaticBackupPrefix = "@auto_pb_backup_"

type seekReaderAt struct {
	r io.ReadSeeker
}

func (s *seekReaderAt) ReadAt(p []byte, off int64) (int, error) {
	if _, err := s.r.Seek(off, io.SeekStart); err != nil {
		return 0, err
	}
	return io.ReadFull(s.r, p)
}

func isValidBackupArchive(fsys *filesystem.System, key string) bool {
	reader, err := fsys.GetReader(key)
	if err != nil {
		return false
	}
	defer reader.Close()

	size := reader.Size()
	if size <= 0 {
		return false
	}
	zr, err := zip.NewReader(&seekReaderAt{r: reader}, size)
	if err != nil || len(zr.File) == 0 {
		return false
	}
	for _, f := range zr.File {
		if f.Name == "data.db" {
			rc, err := f.Open()
			if err != nil {
				return false
			}
			var header [16]byte
			_, readErr := io.ReadFull(rc, header[:])
			_ = rc.Close()
			return readErr == nil && string(header[:]) == "SQLite format 3\x00"
		}
	}
	return false
}

// CatchUpBackup runs the configured PocketBase backup job once if the latest
// scheduled backup was missed while the service was offline.
func CatchUpBackup(pb core.App, now time.Time) error {
	expression := pb.Settings().Backups.Cron
	if expression == "" {
		return nil
	}
	schedule, err := cron.NewSchedule(expression)
	if err != nil {
		return err
	}
	minute := now.Truncate(time.Minute)
	// Leave an imminent scheduled execution to the normal scheduler.
	if schedule.IsDue(cron.NewMoment(minute)) || schedule.IsDue(cron.NewMoment(minute.Add(time.Minute))) {
		return nil
	}

	fsys, err := pb.NewBackupsFilesystem()
	if err != nil {
		return err
	}
	defer fsys.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	fsys.SetContext(ctx)
	files, err := fsys.List(automaticBackupPrefix)
	if err != nil {
		return err
	}
	horizon := minute.AddDate(-1, 0, -1)
	for _, file := range files {
		if file.IsDir || !strings.HasSuffix(file.Key, ".zip") {
			continue
		}
		if !isValidBackupArchive(fsys, file.Key) {
			pb.Logger().Warn("忽略损坏的自动备份归档，将继续评估是否需要补做备份", "key", file.Key)
			continue
		}
		if file.ModTime.After(horizon) {
			horizon = file.ModTime
		}
	}
	missed := false
	for slot := minute.Add(-time.Minute); slot.After(horizon); slot = slot.Add(-time.Minute) {
		if schedule.IsDue(cron.NewMoment(slot)) {
			missed = true
			break
		}
	}
	if !missed || pb.Store().Has(core.StoreKeyActiveBackup) || pb.Settings().Backups.Cron != expression {
		return nil
	}
	for _, job := range pb.Cron().Jobs() {
		if job.Id() == automaticBackupJobID {
			pb.Logger().Info("补做自动备份", "schedule", expression)
			job.Run()
			return nil
		}
	}
	return fmt.Errorf("已配置自动备份但未找到对应的调度任务")
}
