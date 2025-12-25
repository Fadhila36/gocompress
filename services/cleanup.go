package services

import (
	"log"
	"os"
	"time"
)

// ScheduleCleanup schedules a file to be deleted after a specified duration
func ScheduleCleanup(filePath string, delay time.Duration) {
	time.AfterFunc(delay, func() {
		err := os.Remove(filePath)
		if err != nil {
			if os.IsNotExist(err) {
				return // Already gone, no worries
			}
			log.Printf("Failed to delete file %s: %v", filePath, err)
		} else {
			log.Printf("Cleanup: Deleted file %s", filePath)
		}
	})
}
