package router

import (
	"sync"
	"testing"
)

func TestLimiterConcurrentAccess(t *testing.T) {
	limiter := CreateLimiter(100000, false)

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			ip := "127.0.0.1"
			if n%2 == 0 {
				ip = "127.0.0.2"
			}
			for range 200 {
				_ = limiter.CheckNewRequest(ip)
			}
		}(i)
	}

	for i := range 10 {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for range 200 {
				limiter.SetMaxReqPerMin(100000)
				limiter.SetBlock(false)
				_ = limiter.CheckNewRequest("127.0.0.3")
			}
		}(i)
	}

	wg.Wait()
}
