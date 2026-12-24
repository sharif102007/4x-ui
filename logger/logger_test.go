package logger

import (
	"sync"
	"testing"
)

func TestConcurrentBuffer(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 3000; n++ {
				addToBuffer("INFO", "sample")
				if n%10 == 0 {
					GetLogs(5, "INFO")
				}
			}
		}()
	}
	wg.Wait()
	if len(GetLogs(7, "INFO")) != 7 || len(logBuffer) != logCapacity {
		t.Fatal("invalid ring size")
	}
}
